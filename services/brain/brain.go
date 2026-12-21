package brain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/memory"
	onboardingdomain "telebrain/domain/onboarding"
	"telebrain/domain/project"
	"telebrain/domain/relay"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
)

const (
	noReplyFallback = "（沒有回應）"
	// errorSuffix, reloadedSuffix and reloadFailedSuffix follow the display name of the assistant.
	errorSuffix    = "出錯：\n"
	secondsPerHour = 3600

	// summaryPrompt asks for the continuation summary before a session is closed.
	summaryPrompt = "[telebrain-session-summary]\n請用簡短繁體中文寫出目前對話的延續摘要，只保留進行中的約定、偏好與未完成事項。\n只輸出摘要本文，不要問候、不要條列標題、不要呼叫任何工具（含 send_message）。"
	// summaryInjectPrefix and memoryInjectPrefix start the silent turns a new main-chat session receives.
	summaryInjectPrefix = "以下是先前對話的延續摘要，請接續：\n"
	memoryInjectPrefix  = "以下是使用者長期記憶的標題索引（全域與本聊天）。標題就是規則時直接遵守；需要細節時用 memory_get 讀內容、memory_search 搜尋。\n"
	summaryMaxChars     = 4000
	summaryTimeout      = 45 * time.Second
	fileFailurePrefix   = "⚠️ 檔案送出失敗："
	reloadedSuffix      = " session 已重載。"
	reloadFailedSuffix  = "重載失敗："

	systemPromptUpdatedReply = "system prompt 已更新。"
	systemPromptClearedReply = "system prompt 已清除。"
	systemPromptFailedPrefix = "設定 system prompt 失敗："
	// slotLockAttempts is how often SetSystemPrompt retries when the session it locked has been replaced.
	slotLockAttempts = 3
)

var errNoFileSender = errors.New("no file sender is configured")

// SessionReader reads the recorded session of a conversation.
type SessionReader interface {
	Handle(ctx context.Context, chatID string, threadID *string) (*session.Record, error)
}

// SessionWriter records the session of a conversation.
type SessionWriter interface {
	Handle(ctx context.Context, record session.Record) error
}

// MemoryReader lists the unexpired memories a conversation sees.
type MemoryReader interface {
	Handle(ctx context.Context, viewer memory.Scope) ([]memory.Memory, error)
}

// SummaryWriter stores the continuation summary of a conversation.
type SummaryWriter interface {
	Handle(ctx context.Context, chatID string, threadID *string, summary string) error
}

// ProjectLister lists every project, in name order.
type ProjectLister interface {
	Handle(ctx context.Context) ([]project.Project, error)
}

// ReplySource hands out the reply the agent queued for a conversation.
type ReplySource interface {
	Pop(chatID string, threadID *string) (relay.Reply, bool)
}

// AttachmentReceiver downloads the attachment of a message into the working directory cwd of its session and returns the
// notice that goes before the agent prompt and, for a stored photo, its absolute path.
type AttachmentReceiver interface {
	Handle(ctx context.Context, cwd string, message chat.IncomingMessage) (notice, imagePath string)
}

// Options are the collaborators and settings of a Brain.
type Options struct {
	Messenger     chat.Messenger
	Resolver      domain.Resolver
	SessionReader SessionReader
	SessionWriter SessionWriter
	Replies       ReplySource
	Memories      MemoryReader
	SummaryWriter SummaryWriter
	// AccessNote is the silent turn that tells a new session what its agent may use in home; nil sends none.
	AccessNote func(ctx context.Context, agentName, home string) string
	// Files sends the files an agent reply carries; without it every such file is reported as not sent.
	Files chat.FileSender
	// Attachments downloads the documents and photos users upload; without it one is handled as its caption alone.
	Attachments AttachmentReceiver
	// Topics ends the topics /close works on.
	Topics chat.TopicManager
	// SessionDeleter removes the session record of a closed topic.
	SessionDeleter SessionDeleter
	Brain          settingsdomain.BrainConfig
	// Agents are the configured agents the briefing lists.
	Agents       map[string]settingsdomain.AgentConfig
	GroupID      int64
	HomeThreadID *int64
	// Home is the working directory of the sessions of an agent.
	Home       func(agentName string) (string, error)
	MCPServers []domain.MCPServer
	// AdviceMCPServers are the MCP servers of one turn of the discussion of an advice, which end revokes; nil gives such a
	// turn MCPServers.
	AdviceMCPServers func(adviceID int64) (servers []domain.MCPServer, end func())
	// HeartbeatAccess is what the session of one heartbeat run is opened with: the MCP servers with a credential of its
	// own, the gate of a run nobody is online for, and what the agent may use; end revokes the credential. briefing marks
	// the run of the daily briefing. nil opens such a session with MCPServers and Gate.
	HeartbeatAccess func(ctx context.Context, agentName, home string, briefing bool) (servers []domain.MCPServer, gate domain.PermissionGate, note string, end func())
	// Gate is the gate of a session whose agent cannot be told to ask before every tool.
	Gate domain.PermissionGate
	// HomeGate makes the gate of a session in the home of an agent that can; nil leaves every session with Gate.
	HomeGate func(agentName, home string) domain.PermissionGate
	// Advice connects the brain to the discussion of inbox advice; without it a reply to an advice is an ordinary message.
	Advice AdviceDiscussion
	// Followups gives the sessions the results of finished followups.
	Followups FollowupNotices
	// Studios gives the session of the main conversation the reports and failures of the studios.
	Studios StudioNotices
	// HomeMessages keeps the owner's own messages of the main conversation so they get ids; nil keeps none.
	HomeMessages HomeMessages
	// AdminID is the sender id of the owner, whose messages of the main conversation get ids.
	AdminID string
	// Turns is told how the turns that answer users end; nil records nothing.
	Turns onboardingdomain.TurnRecorder
	// Now is time.Now in production.
	Now func() time.Time
}

// Brain hands user messages to agent sessions, one per conversation.
type Brain struct {
	options Options

	ensureMutex sync.Mutex
	slotsMutex  sync.Mutex
	slots       map[slotKey]*slot
	// advices are the advice whose messages are being answered, by advice id.
	advicesMutex sync.Mutex
	advices      map[int64]*adviceRun
	// beating is held while a heartbeat runs.
	beating sync.Mutex
	// reminders are what the heartbeat sent and the session of the main conversation has not been told.
	remindersMutex sync.Mutex
	reminders      []string
	// owner is the running turn of the main conversation that an owner message with an id started.
	owner ownerTurn
	// studioUnsent holds the studio notices the coordinator answered whose message was not sent or recorded, by event id.
	studioUnsentMutex sync.Mutex
	studioUnsent      map[int64]*unsentNotice
}

type slotKey struct {
	chatID    string
	threadID  string
	hasThread bool
}

func newSlotKey(chatID string, threadID *string) slotKey {
	if threadID == nil {
		return slotKey{chatID: chatID}
	}
	return slotKey{chatID: chatID, threadID: *threadID, hasThread: true}
}

// slot is the live agent session of a conversation; a turn holds turn for its whole length.
type slot struct {
	session  domain.Session
	openedAt time.Time
	// cwd is the working directory of the session: the home of its agent.
	cwd string
	// record is the session record last written for this conversation.
	record session.Record

	turn sync.Mutex

	mutex       sync.Mutex
	streamed    []string
	isStreaming bool
	live        *liveStatus
}

// onEvent collects the text of the running turn and feeds the placeholder status.
func (active *slot) onEvent(ctx context.Context, event domain.Event) {
	active.mutex.Lock()
	if event.Kind == domain.EventText && event.Text != "" && active.isStreaming {
		active.streamed = append(active.streamed, event.Text)
	}
	live := active.live
	active.mutex.Unlock()
	if live != nil {
		live.onEvent(ctx, event)
	}
}

// New creates the brain.
func New(options Options) *Brain {
	if options.Now == nil {
		options.Now = time.Now
	}
	return &Brain{options: options, slots: map[slotKey]*slot{}, advices: map[int64]*adviceRun{}}
}

// Handle gives the message to the agent session of its conversation and delivers the reply.
// The reply is edited into a placeholder message sent when the turn starts.
func (brain *Brain) Handle(ctx context.Context, message chat.IncomingMessage) error {
	if advice, found := brain.adviceOf(ctx, message); found {
		return brain.discuss(ctx, message, advice)
	}
	active, err := brain.ensureSlot(ctx, message.ConversationID, message.ThreadID, false)
	if err != nil {
		brain.recordFailure(brain.agentOf(ctx, message.ConversationID, message.ThreadID), failureText(err))
		return err
	}
	notice, images := brain.receiveAttachments(ctx, active.cwd, message)
	homeID := brain.recordHome(ctx, message)
	text := HomeTag(message, homeID) + brain.takeReminders(message.ConversationID, message.ThreadID) + notice + message.Text
	err = brain.runTurn(ctx, active, message.ConversationID, message.ThreadID, text, images, homeID)
	if err != nil {
		brain.recordFailure(brain.agentOf(ctx, message.ConversationID, message.ThreadID), failureText(err))
	}
	return err
}

// receiveAttachments downloads the attachments of a message and of the rest of its album into cwd. It returns their
// notices in order and the absolute paths of the stored photos.
func (brain *Brain) receiveAttachments(ctx context.Context, cwd string, message chat.IncomingMessage) (notices string, images []string) {
	if brain.options.Attachments == nil {
		return "", nil
	}
	for _, part := range append([]chat.IncomingMessage{message}, message.Album...) {
		if part.Attachment == nil {
			continue
		}
		notice, image := brain.options.Attachments.Handle(ctx, cwd, part)
		notices += notice
		if image != "" {
			images = append(images, image)
		}
	}
	return notices, images
}

// Working tells whether a turn of a conversation or a topic is running, and whether a discussion of an advice is.
func (brain *Brain) Working() (conversation, advice bool) {
	brain.slotsMutex.Lock()
	for _, active := range brain.slots {
		if !active.turn.TryLock() {
			conversation = true
			continue
		}
		active.turn.Unlock()
	}
	brain.slotsMutex.Unlock()
	brain.advicesMutex.Lock()
	defer brain.advicesMutex.Unlock()
	return conversation, len(brain.advices) > 0
}

// Close ends every live session.
func (brain *Brain) Close(ctx context.Context) {
	brain.slotsMutex.Lock()
	slots := brain.slots
	brain.slots = map[slotKey]*slot{}
	brain.slotsMutex.Unlock()
	for _, active := range slots {
		_ = active.session.Close(ctx)
	}
}

func (brain *Brain) getSlot(chatID string, threadID *string) *slot {
	brain.slotsMutex.Lock()
	defer brain.slotsMutex.Unlock()
	return brain.slots[newSlotKey(chatID, threadID)]
}

func (brain *Brain) removeSlot(ctx context.Context, chatID string, threadID *string) {
	brain.slotsMutex.Lock()
	active := brain.slots[newSlotKey(chatID, threadID)]
	delete(brain.slots, newSlotKey(chatID, threadID))
	brain.slotsMutex.Unlock()
	if active != nil {
		_ = active.session.Close(ctx)
	}
}

// isMainChat is the conversation the briefing is sent in: the home topic of the group, or any chat without topics.
func (brain *Brain) isMainChat(chatID string, threadID *string) bool {
	group := strconv.FormatInt(brain.options.GroupID, 10)
	home := brain.options.HomeThreadID
	switch {
	case home != nil && chatID == group:
		return threadID != nil && *threadID == strconv.FormatInt(*home, 10)
	default:
		return threadID == nil
	}
}

// openRequest says how a session is opened.
type openRequest struct {
	// forceNew skips the resume and replaces a live session.
	forceNew bool
	// agent names the agent to open instead of the recorded or default one.
	agent *string
	// summaryEverywhere gives topic sessions the stored summary too, as the session of an agent switch gets it.
	summaryEverywhere bool
}

// ensureSlot returns the live session of the conversation: the one in memory while it is young, else one
// resumed from the recorded id, else a new one. forceNew skips the resume.
func (brain *Brain) ensureSlot(ctx context.Context, chatID string, threadID *string, forceNew bool) (*slot, error) {
	return brain.openSlot(ctx, chatID, threadID, openRequest{forceNew: forceNew})
}

func (brain *Brain) openSlot(ctx context.Context, chatID string, threadID *string, request openRequest) (*slot, error) {
	forceNew := request.forceNew
	// 到期的 session 必須在取得 ensureMutex 之前收掉
	if existing := brain.getSlot(chatID, threadID); existing != nil && !forceNew && brain.isExpired(existing) {
		brain.closeSlot(ctx, existing, chatID, threadID, brain.isMainChat(chatID, threadID))
	}
	brain.ensureMutex.Lock()
	defer brain.ensureMutex.Unlock()

	// 1. 沿用記憶體裡還沒過期的 session
	if existing := brain.getSlot(chatID, threadID); existing != nil {
		if !forceNew && !brain.isExpired(existing) {
			return existing, nil
		}
		brain.removeSlot(ctx, chatID, threadID)
	}

	// 2. 解析 agent；有記錄且未強制重開時先試恢復
	recorded, err := brain.options.SessionReader.Handle(ctx, chatID, threadID)
	if err != nil {
		return nil, fmt.Errorf("read session record: %w", err)
	}
	agentName := brain.options.Brain.Agent
	if recorded != nil && recorded.Agent != nil {
		agentName = *recorded.Agent
	}
	// 紀錄的 agent 為 NULL 或 session id 為空時，沒有可恢復的 agent session
	canResume := recorded != nil && recorded.Agent != nil && recorded.AgentSessionID != ""
	if request.agent != nil {
		agentName = *request.agent
	}
	resolved, err := brain.options.Resolver.Resolve(ctx, agentName)
	if err != nil {
		return nil, err
	}
	cwd, err := brain.options.Home(agentName)
	if err != nil {
		return nil, err
	}
	active := &slot{openedAt: brain.options.Now(), cwd: cwd}
	openOptions := brain.sessionOptions(ctx, agentName, resolved, active)
	isNew := true
	if canResume && !forceNew {
		resumed, resumeErr := resolved.Backend.Resume(ctx, recorded.AgentSessionID, openOptions)
		if resumeErr == nil {
			active.session, isNew = resumed, false
		} else {
			slog.WarnContext(ctx, "resume failed, opening a new session", "chat_id", chatID, "error", resumeErr)
		}
	}
	if active.session == nil {
		opened, openErr := resolved.Backend.Open(ctx, openOptions)
		if openErr != nil {
			return nil, openErr
		}
		active.session = opened
	}

	// 3. 記錄 session 並登記
	record := session.Record{ChatID: chatID, ThreadID: threadID, AgentSessionID: active.session.ID(), Agent: &agentName}
	if recorded != nil {
		record.SystemPrompt = recorded.SystemPrompt
	}
	if err := brain.options.SessionWriter.Handle(ctx, record); err != nil {
		_ = active.session.Close(ctx)
		return nil, fmt.Errorf("record session: %w", err)
	}
	active.record = record
	brain.slotsMutex.Lock()
	brain.slots[newSlotKey(chatID, threadID)] = active
	brain.slotsMutex.Unlock()

	// 4. 新建的底層 session 先送 system prompt 與開場說明
	if isNew {
		brain.tellAccess(ctx, active, agentName)
		brain.introduce(ctx, active, chatID, threadID, recorded, request.summaryEverywhere)
		brain.syncRecord(ctx, active)
	}
	return active, nil
}

// sessionOptions are how a session of the conversation or of an advice discussion is opened or resumed: in the home of
// the agent, held in active. An agent that can be told to ask before every tool is told to and gets the gate of its
// home; any other keeps Gate.
func (brain *Brain) sessionOptions(ctx context.Context, agentName string, resolved domain.Resolved, active *slot) domain.OpenOptions {
	options := domain.OpenOptions{
		Cwd: active.cwd, Mode: domain.ModeAuto, Gate: brain.options.Gate,
		Model: resolved.Model, Effort: resolved.Effort, MCPServers: brain.options.MCPServers,
		OnEvent: func(event domain.Event) { active.onEvent(context.WithoutCancel(ctx), event) },
	}
	if brain.options.HomeGate != nil && domain.AsksBeforeEveryTool(resolved) {
		options.AskBeforeEveryTool, options.Gate = true, brain.options.HomeGate(agentName, active.cwd)
	}
	return options
}

// syncRecord writes the session record again when the session id changed since it was written, as happens
// after the first turn of an agent that reports its id late.
func (brain *Brain) syncRecord(ctx context.Context, active *slot) {
	id := active.session.ID()
	if id == "" || id == active.record.AgentSessionID {
		return
	}
	record := active.record
	record.AgentSessionID = id
	if err := brain.options.SessionWriter.Handle(ctx, record); err != nil {
		slog.WarnContext(ctx, "could not record the session id", "chat_id", record.ChatID, "error", err)
		return
	}
	active.record = record
}

// tellAccess sends a new session what its agent may use.
func (brain *Brain) tellAccess(ctx context.Context, active *slot, agentName string) {
	if brain.options.AccessNote != nil {
		ctx = domain.WithRunKind(ctx, domain.RunSessionOpen)
		_, _ = active.session.Prompt(ctx, brain.options.AccessNote(ctx, agentName, active.cwd))
	}
}

// introduce sends the other silent turns a new session starts with: the recorded thread system prompt, then in the main chat
// the briefing and the visible memories, then the stored summary in the main chat or, with summaryEverywhere, in any
// conversation.
func (brain *Brain) introduce(ctx context.Context, active *slot, chatID string, threadID *string, recorded *session.Record, summaryEverywhere bool) {
	ctx = domain.WithRunKind(ctx, domain.RunSessionOpen)
	if recorded != nil && recorded.SystemPrompt != nil && *recorded.SystemPrompt != "" {
		_, _ = active.session.Prompt(ctx, *recorded.SystemPrompt)
	}
	isMain := brain.isMainChat(chatID, threadID)
	if isMain {
		briefing := Briefing(brain.options.Brain.Briefing, brain.options.Agents, brain.options.Brain.OperatorSalutation)
		if brain.options.HomeMessages != nil && brain.isHomeConversation(chatID, threadID) {
			briefing += "\n\n" + homeMessageNote
		}
		_, _ = active.session.Prompt(ctx, briefing)
		brain.injectMemories(ctx, active, chatID, threadID)
	}
	if (isMain || summaryEverywhere) && recorded != nil && recorded.Summary != nil && *recorded.Summary != "" {
		_, _ = active.session.Prompt(ctx, summaryInjectPrefix+*recorded.Summary)
	}
}

// injectMemories gives the session the title index of the memories the conversation sees; nothing is sent when there
// are none.
func (brain *Brain) injectMemories(ctx context.Context, active *slot, chatID string, threadID *string) {
	if brain.options.Memories == nil {
		return
	}
	memories, err := brain.options.Memories.Handle(ctx, memory.Scope{ChatID: &chatID, ThreadID: threadID})
	if err != nil {
		slog.WarnContext(ctx, "could not read the long-term memories", "error", err)
		return
	}
	if len(memories) == 0 {
		return
	}
	_, _ = active.session.Prompt(domain.WithRunKind(ctx, domain.RunSessionOpen), memoryInjectPrefix+memory.FormatIndex(memories))
}

// Reload ends the session of a conversation and opens a new one with a fresh briefing, as /reset asks.
// A running turn is cancelled first; in the main chat the session is asked for a continuation summary before
// it is closed. The result is the text to answer the user with.
func (brain *Brain) Reload(ctx context.Context, chatID string, threadID *string) string {
	brain.closeLive(ctx, chatID, threadID, brain.isMainChat(chatID, threadID))
	if _, err := brain.ensureSlot(ctx, chatID, threadID, true); err != nil {
		slog.ErrorContext(ctx, "could not reload the session", "chat_id", chatID, "error", err)
		return brain.options.Brain.AssistantName() + reloadFailedSuffix + err.Error()
	}
	return brain.options.Brain.AssistantName() + reloadedSuffix
}

// isExpired reports whether the session has been open longer than session_reset_after_hours.
func (brain *Brain) isExpired(active *slot) bool {
	lifetime := time.Duration(brain.options.Brain.SessionResetAfterHours) * secondsPerHour * time.Second
	return brain.options.Now().Sub(active.openedAt) > lifetime
}

// closeLive ends the live session of a conversation after cancelling its running turn; with withSummary it is
// asked for a continuation summary first.
func (brain *Brain) closeLive(ctx context.Context, chatID string, threadID *string, withSummary bool) {
	if active := brain.getSlot(chatID, threadID); active != nil {
		brain.closeSlot(ctx, active, chatID, threadID, withSummary)
	}
}

// closeSlot ends active as closeLive does; it does nothing when the conversation has meanwhile been given
// another session.
func (brain *Brain) closeSlot(ctx context.Context, active *slot, chatID string, threadID *string, withSummary bool) {
	if !active.turn.TryLock() {
		if err := active.session.Cancel(ctx); err != nil {
			slog.WarnContext(ctx, "could not cancel the running turn", "chat_id", chatID, "error", err)
		}
		active.turn.Lock()
	}
	defer active.turn.Unlock()
	if current := brain.getSlot(chatID, threadID); current != active {
		return
	}
	if withSummary {
		brain.summarize(ctx, active, chatID, threadID)
	}
	brain.removeSlot(ctx, chatID, threadID)
}

// SwitchAgent replaces the session of a conversation with a new one of the named enabled agent, keeping the
// system prompt of the record. Any live session, in the main chat or a topic, is asked for
// a summary first, and the new session receives it. An unknown or disabled name changes nothing.
func (brain *Brain) SwitchAgent(ctx context.Context, chatID string, threadID *string, name string) string {
	if agent, isConfigured := brain.options.Agents[name]; !isConfigured || !agent.Enabled {
		return fmt.Sprintf("找不到 agent %q。", name)
	}
	brain.closeLive(ctx, chatID, threadID, true)
	if _, err := brain.openSlot(ctx, chatID, threadID, openRequest{forceNew: true, agent: &name, summaryEverywhere: true}); err != nil {
		slog.ErrorContext(ctx, "could not switch the agent", "chat_id", chatID, "agent", name, "error", err)
		return "切換 agent 失敗：" + err.Error()
	}
	return fmt.Sprintf("已切換到 agent %s 並重建 session。", name)
}

// SetSystemPrompt stores the thread system prompt of a conversation, opening its session when none is live, and
// sends a non-empty prompt to the live session at once as a turn nobody sees; an empty prompt clears it and
// sends nothing.
func (brain *Brain) SetSystemPrompt(ctx context.Context, chatID string, threadID *string, prompt string) string {
	active, err := brain.lockSlot(ctx, chatID, threadID)
	if err != nil {
		slog.ErrorContext(ctx, "could not open the session for the system prompt", "chat_id", chatID, "error", err)
		return systemPromptFailedPrefix + err.Error()
	}
	defer active.turn.Unlock()
	brain.syncRecord(ctx, active)
	record := active.record
	record.SystemPrompt = nil
	if prompt != "" {
		record.SystemPrompt = &prompt
	}
	if err := brain.options.SessionWriter.Handle(ctx, record); err != nil {
		return systemPromptFailedPrefix + err.Error()
	}
	active.record = record
	if prompt == "" {
		return systemPromptClearedReply
	}
	if _, err := brain.silentTurn(domain.WithRunKind(ctx, domain.RunSessionOpen), active, chatID, threadID, prompt); err != nil {
		slog.WarnContext(ctx, "the live session did not take the system prompt", "chat_id", chatID, "error", err)
	}
	brain.syncRecord(ctx, active)
	return systemPromptUpdatedReply
}

// lockSlot returns the live session of the conversation, opened when needed, with its turn lock held; the caller
// must unlock it. A session replaced while waiting for the lock is looked up again.
func (brain *Brain) lockSlot(ctx context.Context, chatID string, threadID *string) (*slot, error) {
	for attempts := 0; attempts < slotLockAttempts; {
		active, err := brain.ensureSlot(ctx, chatID, threadID, false)
		if err != nil {
			return nil, err
		}
		active.turn.Lock()
		if brain.getSlot(chatID, threadID) == active {
			return active, nil
		}
		attempts++
		active.turn.Unlock()
	}
	return nil, errors.New("the session kept being replaced")
}

// summarize asks the live session for a continuation summary and stores it. A failed, late or blank
// summary leaves the stored one alone, and a reply the turn queued with send_message is discarded.
func (brain *Brain) summarize(ctx context.Context, active *slot, chatID string, threadID *string) {
	summary, err := brain.silentTurn(domain.WithRunKind(ctx, domain.RunSessionSummary), active, chatID, threadID, summaryPrompt)
	if err != nil {
		slog.WarnContext(ctx, "summary turn failed, keeping the stored summary", "chat_id", chatID, "error", err)
		return
	}
	if summary == "" || brain.options.SummaryWriter == nil {
		return
	}
	if runes := []rune(summary); len(runes) > summaryMaxChars {
		summary = string(runes[:summaryMaxChars])
	}
	if err := brain.options.SummaryWriter.Handle(ctx, chatID, threadID, summary); err != nil {
		slog.WarnContext(ctx, "could not store the summary", "chat_id", chatID, "error", err)
	}
}

// silentTurn prompts the session with text for a turn nobody sees: the caller must hold the turn lock of active.
// The streamed text is returned, not delivered, and a reply the turn queued with send_message is discarded.
func (brain *Brain) silentTurn(ctx context.Context, active *slot, chatID string, threadID *string, text string) (string, error) {
	streamed, _, _, err := brain.quietTurn(ctx, active, chatID, threadID, text)
	return streamed, err
}

// quietTurn runs a turn as silentTurn does and also returns the reply the turn queued with send_message for the
// conversation; the bool is false when it queued none.
func (brain *Brain) quietTurn(ctx context.Context, active *slot, chatID string, threadID *string, text string) (string, relay.Reply, bool, error) {
	active.mutex.Lock()
	active.streamed, active.isStreaming = nil, true
	active.mutex.Unlock()
	turnCtx, cancel := context.WithTimeout(ctx, summaryTimeout)
	_, err := active.session.Prompt(turnCtx, text)
	cancel()
	active.mutex.Lock()
	streamed := strings.TrimSpace(strings.Join(active.streamed, ""))
	active.streamed, active.isStreaming = nil, false
	active.mutex.Unlock()
	reply, queued := brain.options.Replies.Pop(chatID, threadID)
	return streamed, reply, queued, err
}

// resolvedReply is what a turn delivers.
type resolvedReply struct {
	text   string
	format chat.Format
	files  []relay.File
}

func (brain *Brain) runPrompt(ctx context.Context, active *slot, chatID string, threadID *string, text string) {
	if err := brain.runTurn(ctx, active, chatID, threadID, text, nil, 0); err != nil {
		slog.ErrorContext(ctx, "could not run the turn", "chat_id", chatID, "error", err)
	}
}

// runTurn runs one ordinary turn once the session is free; it fails when no session can take the turn. homeID is the id
// of the owner message of the main conversation that started the turn, 0 for none.
func (brain *Brain) runTurn(ctx context.Context, active *slot, chatID string, threadID *string, text string, images []string, homeID int64) error {
	active.turn.Lock()
	defer active.turn.Unlock()
	brain.runHeldTurn(ctx, active, chatID, threadID, text, images, nil, homeID)
	return nil
}

// runHeldTurn runs one turn on a session whose turn the caller holds; images are the photos of the turn. A turn that
// discusses an advice replies to the message that started it, takes the reply queued under its own thread id, and leaves
// its reply in the discussion.
func (brain *Brain) runHeldTurn(ctx context.Context, active *slot, chatID string, threadID *string, text string, images []string, turn *adviceTurn, homeID int64) {
	replyThread := threadID
	if turn != nil {
		replyThread = turn.replyThread
	} else {
		brain.drainFollowups(ctx, active, chatID, threadID)
		brain.drainStudios(ctx, active, chatID, threadID)
	}

	// 1. 佔位訊息
	request := chat.SendRequest{ChatID: chatID, ThreadID: threadID, Text: labelInitial, Format: chat.FormatPlain}
	if turn != nil {
		request.ReplyToMessageID = &turn.replyTo
	}
	placeholder, err := brain.options.Messenger.Send(ctx, request)
	if err != nil {
		slog.WarnContext(ctx, "could not send the placeholder", "error", err)
		if turn != nil {
			brain.options.Advice.RecordReply(ctx, turn.adviceID, "送出佔位訊息失敗："+err.Error(), chatID, threadID, nil)
		}
		return
	}
	live := startLiveStatus(ctx, brain.options.Messenger, chatID, placeholder)
	active.mutex.Lock()
	active.live, active.streamed, active.isStreaming = live, nil, true
	active.mutex.Unlock()

	// 2. 跑一輪並決定回覆
	kind := domain.RunChat
	if turn != nil {
		kind = domain.RunAdviceDiscussion
	}
	promptErr := brain.promptOwned(domain.WithRunKind(ctx, kind), active, text, images, homeID)
	if turn == nil {
		brain.syncRecord(ctx, active)
	}
	var resolved resolvedReply
	var timeout *domain.TimeoutError
	isTimedOut := errors.As(promptErr, &timeout) && timeout.Phase == domain.PhasePrompt
	if promptErr != nil {
		slog.ErrorContext(ctx, "agent turn failed", "chat_id", chatID, "error", promptErr)
		resolved = brain.errorReply(promptErr)
	} else {
		resolved = brain.takeReply(chatID, replyThread, active)
	}
	live.close()
	active.mutex.Lock()
	active.live, active.isStreaming = nil, false
	active.mutex.Unlock()

	// 3. 送出回覆
	finalID, isDelivered := brain.deliver(ctx, chatID, threadID, placeholder, resolved)
	brain.recordTurn(active, promptErr, isDelivered)
	if turn != nil {
		var recorded *int64
		if number, parseErr := strconv.ParseInt(finalID, 10, 64); parseErr == nil {
			recorded = &number
		}
		brain.options.Advice.RecordReply(ctx, turn.adviceID, resolved.text, chatID, threadID, recorded)
	}
	brain.sendFiles(ctx, chatID, threadID, resolved.files)
	if isTimedOut && turn == nil {
		brain.removeSlot(ctx, chatID, threadID)
		if _, err := brain.ensureSlot(ctx, chatID, threadID, true); err != nil {
			slog.ErrorContext(ctx, "could not reopen the session after a timeout", "chat_id", chatID, "error", err)
		}
	}
}

// promptSession runs the turn of text, with the images attached when the session takes them.
func promptSession(ctx context.Context, session domain.Session, text string, images []string) error {
	if attaching, ok := session.(domain.ImageSession); ok && len(images) > 0 {
		_, err := attaching.PromptWithImages(ctx, text, images)
		return err
	}
	_, err := session.Prompt(ctx, text)
	return err
}

// errorText is what the chat is told when a turn failed.
func (brain *Brain) errorText(err error) string {
	return brain.options.Brain.AssistantName() + errorSuffix + failureText(err)
}

func (brain *Brain) errorReply(err error) resolvedReply {
	return resolvedReply{text: brain.errorText(err), format: chat.FormatPlain}
}

// failureText is the error of a failed turn, with the login hint before it when the error calls for one.
func failureText(err error) string {
	text := err.Error()
	if line := domain.LoginHint(text); line != "" {
		return line + "\n" + text
	}
	return text
}

// recordTurn tells the recorder how a turn ended; a reply that could not be sent says nothing about the brain.
func (brain *Brain) recordTurn(active *slot, promptErr error, isDelivered bool) {
	switch {
	case promptErr != nil:
		brain.recordFailure(*active.record.Agent, failureText(promptErr))
	case isDelivered && brain.options.Turns != nil:
		brain.options.Turns.RecordReply()
	}
}

func (brain *Brain) recordFailure(agent, reason string) {
	if brain.options.Turns != nil {
		brain.options.Turns.RecordFailure(agent, reason)
	}
}

// agentOf is the agent a session of the conversation opens with: the recorded one, else the brain agent.
func (brain *Brain) agentOf(ctx context.Context, chatID string, threadID *string) string {
	recorded, err := brain.options.SessionReader.Handle(ctx, chatID, threadID)
	if err == nil && recorded != nil && recorded.Agent != nil {
		return *recorded.Agent
	}
	return brain.options.Brain.Agent
}

// takeReply prefers the reply the agent queued with send_message, then the streamed text, then a fixed notice.
func (brain *Brain) takeReply(chatID string, threadID *string, active *slot) resolvedReply {
	if reply, isFound := brain.options.Replies.Pop(chatID, threadID); isFound {
		text := reply.Text
		switch {
		case text != "":
		case len(reply.Files) > 0:
			text = relay.FilesOnlyReply
		default:
			text = noReplyFallback
		}
		return resolvedReply{text: text, format: chat.FormatFromLabel(reply.Format), files: reply.Files}
	}
	active.mutex.Lock()
	streamed := strings.TrimSpace(strings.Join(active.streamed, ""))
	active.mutex.Unlock()
	if streamed != "" {
		return resolvedReply{text: streamed, format: chat.DetectFormat(streamed)}
	}
	return resolvedReply{text: noReplyFallback, format: chat.FormatPlain}
}

// sendFiles sends the files of a reply one by one after its text; a file that cannot be sent is named in a plain
// notice that shows only the file name.
func (brain *Brain) sendFiles(ctx context.Context, chatID string, threadID *string, files []relay.File) {
	for _, file := range files {
		err := errNoFileSender
		if brain.options.Files != nil {
			_, err = brain.options.Files.SendFile(ctx, chat.SendFileRequest{ChatID: chatID, ThreadID: threadID, Path: file.Path, Caption: file.Caption})
		}
		if err == nil {
			continue
		}
		slog.WarnContext(ctx, "could not send a file of the reply", "chat_id", chatID, "file", FileDisplayName(file.Path), "error", err)
		notice := fileFailurePrefix + FileDisplayName(file.Path)
		if _, sendErr := brain.options.Messenger.Send(ctx, chat.SendRequest{ChatID: chatID, ThreadID: threadID, Text: notice, Format: chat.FormatPlain}); sendErr != nil {
			slog.WarnContext(ctx, "could not send the file failure notice", "chat_id", chatID, "error", sendErr)
		}
	}
}

// FileDisplayName is the last segment of a file path; a notice shows the file name and never the directories.
func FileDisplayName(path string) string {
	return path[strings.LastIndexAny(path, `/\`)+1:]
}

// deliver edits the placeholder with a plain or html reply; a rich message replaces the placeholder with a new message.
// It returns the id of the message that holds the reply, or "" when a rich message could not be sent, and whether
// the reply reached the chat.
func (brain *Brain) deliver(ctx context.Context, chatID string, threadID *string, placeholder string, reply resolvedReply) (string, bool) {
	messenger := brain.options.Messenger
	if reply.format == chat.FormatRichMessage {
		if err := messenger.Delete(ctx, chatID, placeholder); err != nil {
			slog.WarnContext(ctx, "could not delete the placeholder", "error", err)
		}
		sent, err := messenger.Send(ctx, chat.SendRequest{ChatID: chatID, ThreadID: threadID, Text: reply.text, Format: chat.FormatRichMessage})
		if err != nil {
			slog.WarnContext(ctx, "could not send the rich message", "error", err)
			return "", false
		}
		return sent, true
	}
	fitted := Fit(reply.text, messenger.MaxMessageLength())
	if err := messenger.Edit(ctx, chatID, placeholder, fitted, reply.format); err != nil {
		slog.WarnContext(ctx, "could not edit the placeholder", "error", err)
		return placeholder, false
	}
	return placeholder, true
}
