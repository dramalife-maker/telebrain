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
	errorPrefix     = "大腦出錯：\n"
	secondsPerHour  = 3600

	// summaryPrompt asks for the continuation summary before a session is closed.
	summaryPrompt = "[telebrain-session-summary]\n請用簡短繁體中文寫出目前對話的延續摘要，只保留進行中的約定、偏好與未完成事項。\n只輸出摘要本文，不要問候、不要條列標題、不要呼叫任何工具（含 send_message）。"
	// summaryInjectPrefix and memoryInjectPrefix start the silent turns a new main-chat session receives.
	summaryInjectPrefix = "以下是先前對話的延續摘要，請接續：\n"
	memoryInjectPrefix  = "以下是使用者的長期記憶（偏好與約定），請遵守：\n"
	summaryMaxChars     = 4000
	summaryTimeout      = 45 * time.Second
	fileFailurePrefix   = "⚠️ 檔案送出失敗："
	reloadedReply       = "大腦 session 已重載。"
	reloadFailedPrefix  = "大腦重載失敗："

	noProjectLabel           = "none（已清除專案綁定）"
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

// MemoryReader lists the memories a conversation sees.
type MemoryReader interface {
	Handle(ctx context.Context, viewer memory.Scope) ([]memory.Memory, error)
}

// SummaryWriter stores the continuation summary of a conversation.
type SummaryWriter interface {
	Handle(ctx context.Context, chatID string, threadID *string, summary string) error
}

// ProjectReader reads a project by id, enabled or not; a missing project is project.NotFoundID.
type ProjectReader interface {
	Handle(ctx context.Context, id int64) (project.Project, error)
}

// ProjectFinder finds an enabled project by name; a missing or disabled project is project.NotFoundName.
type ProjectFinder interface {
	Handle(ctx context.Context, name string) (project.Project, error)
}

// ReplySource hands out the reply the agent queued for a conversation.
type ReplySource interface {
	Pop(chatID string, threadID *string) (relay.Reply, bool)
}

// AttachmentReceiver downloads the document of a message into the working directory cwd of its session and returns the
// notice that goes before the agent prompt.
type AttachmentReceiver interface {
	Handle(ctx context.Context, cwd string, message chat.IncomingMessage) string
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
	// Projects reads the project a session record is bound to; without it every session runs in Workdir.
	Projects ProjectReader
	// ProjectFinder finds the project /project switch names and the /task extraction answers with.
	ProjectFinder ProjectFinder
	// ProjectLister lists the projects the /task extraction chooses from.
	ProjectLister ProjectLister
	// Files sends the files an agent reply carries; without it every such file is reported as not sent.
	Files chat.FileSender
	// Attachments downloads the documents users upload; without it a document is handled as its caption alone.
	Attachments AttachmentReceiver
	// Topics opens and ends the topics /task and /close work on.
	Topics chat.TopicManager
	// SessionDeleter removes the session record of a closed topic.
	SessionDeleter SessionDeleter
	Brain          settingsdomain.BrainConfig
	// Agents are the configured agents the briefing lists.
	Agents       map[string]settingsdomain.AgentConfig
	GroupID      int64
	HomeThreadID *int64
	// Workdir is the working directory of the sessions: an empty directory that is not a repository.
	Workdir    string
	MCPServers []domain.MCPServer
	Gate       domain.PermissionGate
	// ProjectGate makes the gate of a session bound to a project; without it every session uses Gate.
	ProjectGate func(project.Project) domain.PermissionGate
	// Advice connects the brain to the discussion of inbox advice; without it a reply to an advice is an ordinary message.
	Advice AdviceDiscussion
	// Audit records the requests an advice discussion turn refuses.
	Audit AuditWriter
	// Followups gives the sessions the results of finished followups.
	Followups FollowupNotices
	// Turns is told how the turns that answer users end; nil records nothing.
	Turns onboardingdomain.TurnRecorder
	// Now is time.Now in production.
	Now func() time.Time
}

// Brain hands user messages to agent sessions, one per conversation.
type Brain struct {
	options Options

	// background counts the turns OpenTask runs after it has answered.
	background  sync.WaitGroup
	ensureMutex sync.Mutex
	slotsMutex  sync.Mutex
	slots       map[slotKey]*slot
	// turns are the advice discussion turns that are running, by conversation.
	turnsMutex sync.Mutex
	turns      map[slotKey]adviceTurn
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
	// provider is the name of the AI Provider the agent of the session runs on.
	provider string
	// gated is true when domain.RequireGated passes the agent of the session.
	gated bool
	// cwd is the working directory of the session: the bound project or the brain workdir.
	cwd string
	// record is the session record last written for this conversation.
	record session.Record

	turn sync.Mutex
	// superseded is set, with turn held, when an advice discussion replaced the session: who waited for the turn must
	// take the session that replaced it.
	superseded bool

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
	return &Brain{options: options, slots: map[slotKey]*slot{}, turns: map[slotKey]adviceTurn{}}
}

// Handle gives the message to the agent session of its conversation and delivers the reply.
// The reply is edited into a placeholder message sent when the turn starts.
func (brain *Brain) Handle(ctx context.Context, message chat.IncomingMessage) error {
	active, err := brain.ensureSlot(ctx, message.ConversationID, message.ThreadID, false)
	if err != nil {
		brain.recordFailure(brain.agentOf(ctx, message.ConversationID, message.ThreadID), failureText(err))
		return err
	}
	notice := ""
	if message.Attachment != nil && brain.options.Attachments != nil {
		notice = brain.options.Attachments.Handle(ctx, active.cwd, message)
	}
	turn, adviceNote, err := brain.adviceTurnFor(ctx, active, message)
	if err != nil {
		return err
	}
	text := Tag(message) + notice + adviceNote + message.Text
	if turn != nil {
		err = brain.runDiscussion(ctx, message.ConversationID, message.ThreadID, text, turn)
	} else {
		err = brain.runTurn(ctx, active, message.ConversationID, message.ThreadID, text)
	}
	if err != nil {
		brain.recordFailure(brain.agentOf(ctx, message.ConversationID, message.ThreadID), failureText(err))
	}
	return err
}

// runDiscussion runs a turn that discusses an advice, in a session that asks the gate before every tool call. Once
// the running turn has ended, the live session is closed and resumed that way, and after the turn it is resumed the
// ordinary way again.
func (brain *Brain) runDiscussion(ctx context.Context, chatID string, threadID *string, text string, turn *adviceTurn) error {
	// 1. 等進行中的回合結束，換成每個工具都徵詢的 session
	ordinary, err := brain.lockSlot(ctx, chatID, threadID)
	if err != nil {
		return err
	}
	brain.syncRecord(ctx, ordinary)
	strict, err := brain.openSlot(ctx, chatID, threadID, openRequest{replacing: ordinary, askEveryTool: true})
	ordinary.superseded = true
	ordinary.turn.Unlock()
	if err != nil {
		return err
	}
	// 2. 不論回合結果都換回一般 session；回合逾時已經換過就不動
	defer func() {
		if brain.getSlot(chatID, threadID) == strict {
			if _, restoreErr := brain.openSlot(ctx, chatID, threadID, openRequest{replacing: strict}); restoreErr != nil {
				slog.WarnContext(ctx, "could not resume the session after an advice discussion", "chat_id", chatID, "error", restoreErr)
			}
		}
		strict.superseded = true
		strict.turn.Unlock()
	}()

	// 3. 回合
	if !strict.gated {
		return &domain.DiscussionRefusedError{AdviceID: turn.adviceID, Provider: strict.provider}
	}
	brain.runHeldTurn(ctx, strict, chatID, threadID, text, turn)
	return nil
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
	// setProject binds the session to project (nil clears the binding) instead of the recorded binding.
	setProject bool
	project    *project.Project
	// replacing is the live session the new one takes over from, whatever its age: the recorded session is resumed and
	// the age is kept. The caller must hold its turn.
	replacing *slot
	// askEveryTool opens a session that asks the gate before every tool call. It is returned with its turn held, which
	// the caller must unlock.
	askEveryTool bool
}

// ensureSlot returns the live session of the conversation: the one in memory while it is young, else one
// resumed from the recorded id, else a new one. forceNew skips the resume.
func (brain *Brain) ensureSlot(ctx context.Context, chatID string, threadID *string, forceNew bool) (*slot, error) {
	return brain.openSlot(ctx, chatID, threadID, openRequest{forceNew: forceNew})
}

func (brain *Brain) openSlot(ctx context.Context, chatID string, threadID *string, request openRequest) (*slot, error) {
	forceNew := request.forceNew
	// 到期的 session 必須在取得 ensureMutex 之前收掉
	if existing := brain.getSlot(chatID, threadID); existing != nil && !forceNew && request.replacing == nil && brain.isExpired(existing) {
		brain.closeSlot(ctx, existing, chatID, threadID, brain.isMainChat(chatID, threadID))
	}
	brain.ensureMutex.Lock()
	defer brain.ensureMutex.Unlock()

	// 1. 沿用記憶體裡還沒過期的 session
	if existing := brain.getSlot(chatID, threadID); existing != nil {
		if !forceNew && request.replacing == nil && !brain.isExpired(existing) {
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
	bound, err := brain.boundProject(ctx, recorded, request)
	if err != nil {
		return nil, err
	}
	cwd := brain.options.Workdir
	if bound != nil {
		cwd = bound.Path
	}
	active := &slot{openedAt: brain.options.Now(), cwd: cwd, provider: resolved.Provider, gated: domain.RequireGated(agentName, resolved) == nil}
	if request.replacing != nil {
		active.openedAt = request.replacing.openedAt
	}
	openOptions := domain.OpenOptions{
		Cwd: cwd, Mode: domain.ModeAuto, Gate: brain.gateFor(bound, newSlotKey(chatID, threadID)),
		Model: resolved.Model, Effort: resolved.Effort, MCPServers: brain.options.MCPServers, AskBeforeEveryTool: request.askEveryTool,
		OnEvent: func(event domain.Event) { active.onEvent(context.WithoutCancel(ctx), event) },
	}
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
		record.ProjectID, record.SystemPrompt = recorded.ProjectID, recorded.SystemPrompt
	}
	if request.setProject {
		record.ProjectID = nil
		if request.project != nil {
			record.ProjectID = &request.project.ID
		}
	}
	if err := brain.options.SessionWriter.Handle(ctx, record); err != nil {
		_ = active.session.Close(ctx)
		return nil, fmt.Errorf("record session: %w", err)
	}
	active.record = record
	if request.askEveryTool {
		// 登記之前就握住回合鎖，別的訊息才不會先用到這個 session
		active.turn.Lock()
	}
	brain.slotsMutex.Lock()
	brain.slots[newSlotKey(chatID, threadID)] = active
	brain.slotsMutex.Unlock()

	// 4. 新建的底層 session 先送 system prompt 與開場說明
	if isNew {
		brain.introduce(ctx, active, chatID, threadID, recorded, bound, request.summaryEverywhere)
		brain.syncRecord(ctx, active)
	}
	return active, nil
}

// boundProject is the project the session is opened for: the one the request names, else the one the record is
// bound to. A bound project that no longer exists, or a brain without project access, gives none.
func (brain *Brain) boundProject(ctx context.Context, recorded *session.Record, request openRequest) (*project.Project, error) {
	if request.setProject {
		return request.project, nil
	}
	if recorded == nil || recorded.ProjectID == nil || brain.options.Projects == nil {
		return nil, nil
	}
	found, err := brain.options.Projects.Handle(ctx, *recorded.ProjectID)
	if project.IsNotFound(err) {
		slog.WarnContext(ctx, "the bound project no longer exists", "project_id", *recorded.ProjectID)
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read project: %w", err)
	}
	return &found, nil
}

// gateFor is the permission gate of a session bound to the project, or the brain's gate when it has none; with the
// advice discussion either one is wrapped by the gate of the turns that discuss an advice.
func (brain *Brain) gateFor(bound *project.Project, key slotKey) domain.PermissionGate {
	base, projectDir := brain.options.Gate, ""
	if bound != nil && brain.options.ProjectGate != nil {
		base, projectDir = brain.options.ProjectGate(*bound), bound.Path
	}
	if brain.options.Advice == nil || base == nil {
		return base
	}
	return &adviceReadGate{base: base, brain: brain, key: key, projectDir: projectDir}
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

// introduce sends the silent turns a new session starts with: the system prompt of the bound project, then the
// recorded thread system prompt, then in the main chat the briefing and the visible memories, then the stored
// summary in the main chat or, with summaryEverywhere, in any conversation.
func (brain *Brain) introduce(ctx context.Context, active *slot, chatID string, threadID *string, recorded *session.Record, bound *project.Project, summaryEverywhere bool) {
	if bound != nil && bound.SystemPrompt != nil && *bound.SystemPrompt != "" {
		_, _ = active.session.Prompt(ctx, *bound.SystemPrompt)
	}
	if recorded != nil && recorded.SystemPrompt != nil && *recorded.SystemPrompt != "" {
		_, _ = active.session.Prompt(ctx, *recorded.SystemPrompt)
	}
	isMain := brain.isMainChat(chatID, threadID)
	if isMain {
		briefing := Briefing(brain.options.Brain.Briefing, brain.options.Agents, brain.options.Brain.OperatorSalutation)
		_, _ = active.session.Prompt(ctx, briefing)
		brain.injectMemories(ctx, active, chatID, threadID)
	}
	if (isMain || summaryEverywhere) && recorded != nil && recorded.Summary != nil && *recorded.Summary != "" {
		_, _ = active.session.Prompt(ctx, summaryInjectPrefix+*recorded.Summary)
	}
}

// injectMemories gives the session the memories the conversation sees; nothing is sent when there are none.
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
	_, _ = active.session.Prompt(ctx, memoryInjectPrefix+memory.FormatList(memories))
}

// Reload ends the session of a conversation and opens a new one with a fresh briefing, as /reset asks.
// A running turn is cancelled first; in the main chat the session is asked for a continuation summary before
// it is closed. The result is the text to answer the user with.
func (brain *Brain) Reload(ctx context.Context, chatID string, threadID *string) string {
	brain.closeLive(ctx, chatID, threadID, brain.isMainChat(chatID, threadID))
	if _, err := brain.ensureSlot(ctx, chatID, threadID, true); err != nil {
		slog.ErrorContext(ctx, "could not reload the session", "chat_id", chatID, "error", err)
		return reloadFailedPrefix + err.Error()
	}
	return reloadedReply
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
		if active.superseded && current != nil {
			brain.closeSlot(ctx, current, chatID, threadID, withSummary)
		}
		return
	}
	if withSummary {
		brain.summarize(ctx, active, chatID, threadID)
	}
	brain.removeSlot(ctx, chatID, threadID)
}

// SwitchAgent replaces the session of a conversation with a new one of the named enabled agent, keeping the
// project binding and system prompt of the record. Any live session, in the main chat or a topic, is asked for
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

// SwitchProject replaces the session of a conversation with a new one bound to the named enabled project and
// opened in its directory; "none" in any letter case clears the binding. The agent and the thread system prompt
// are kept, and no summary is taken. An unknown or disabled name changes nothing.
func (brain *Brain) SwitchProject(ctx context.Context, chatID string, threadID *string, name string) string {
	var target *project.Project
	label := noProjectLabel
	if !strings.EqualFold(name, "none") {
		found, err := brain.options.ProjectFinder.Handle(ctx, name)
		if project.IsNotFound(err) {
			return fmt.Sprintf("找不到專案 %q。", name)
		}
		if err != nil {
			slog.ErrorContext(ctx, "could not look up the project", "project", name, "error", err)
			return "切換專案失敗：" + err.Error()
		}
		target, label = &found, found.Name
	}
	brain.closeLive(ctx, chatID, threadID, false)
	if _, err := brain.openSlot(ctx, chatID, threadID, openRequest{forceNew: true, setProject: true, project: target}); err != nil {
		slog.ErrorContext(ctx, "could not switch the project", "chat_id", chatID, "project", name, "error", err)
		return "切換專案失敗：" + err.Error()
	}
	return fmt.Sprintf("已切換到專案 %s 並重建 session。", label)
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
	if _, err := brain.silentTurn(ctx, active, chatID, threadID, prompt); err != nil {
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
		// 為討論回合換掉的 session 不算失敗
		if !active.superseded {
			attempts++
		}
		active.turn.Unlock()
	}
	return nil, errors.New("the session kept being replaced")
}

// holdSlot locks the turn of active and returns it; when an advice discussion replaced the session while this waited,
// it returns the session that replaced it, with its turn held.
func (brain *Brain) holdSlot(ctx context.Context, active *slot, chatID string, threadID *string) (*slot, error) {
	active.turn.Lock()
	if !active.superseded {
		return active, nil
	}
	active.turn.Unlock()
	return brain.lockSlot(ctx, chatID, threadID)
}

// summarize asks the live session for a continuation summary and stores it. A failed, late or blank
// summary leaves the stored one alone, and a reply the turn queued with send_message is discarded.
func (brain *Brain) summarize(ctx context.Context, active *slot, chatID string, threadID *string) {
	summary, err := brain.silentTurn(ctx, active, chatID, threadID, summaryPrompt)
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
	brain.options.Replies.Pop(chatID, threadID)
	return streamed, err
}

// resolvedReply is what a turn delivers.
type resolvedReply struct {
	text   string
	format chat.Format
	files  []relay.File
}

func (brain *Brain) runPrompt(ctx context.Context, active *slot, chatID string, threadID *string, text string) {
	if err := brain.runTurn(ctx, active, chatID, threadID, text); err != nil {
		slog.ErrorContext(ctx, "could not run the turn", "chat_id", chatID, "error", err)
	}
}

// runTurn runs one ordinary turn once the session is free; it fails when no session can take the turn.
func (brain *Brain) runTurn(ctx context.Context, active *slot, chatID string, threadID *string, text string) error {
	active, err := brain.holdSlot(ctx, active, chatID, threadID)
	if err != nil {
		return err
	}
	defer active.turn.Unlock()
	brain.runHeldTurn(ctx, active, chatID, threadID, text, nil)
	return nil
}

// runHeldTurn runs one turn on a session whose turn the caller holds. A turn that discusses an advice replies to the
// message that started it, may only read the projects, and leaves its reply in the discussion.
func (brain *Brain) runHeldTurn(ctx context.Context, active *slot, chatID string, threadID *string, text string, turn *adviceTurn) {
	brain.drainFollowups(ctx, active, chatID, threadID)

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
	endTurn := func() {}
	if turn != nil {
		endTurn = brain.beginAdviceTurn(chatID, threadID, *turn)
	}
	_, promptErr := active.session.Prompt(ctx, text)
	endTurn()
	brain.syncRecord(ctx, active)
	var resolved resolvedReply
	var timeout *domain.TimeoutError
	isTimedOut := errors.As(promptErr, &timeout) && timeout.Phase == domain.PhasePrompt
	if promptErr != nil {
		slog.ErrorContext(ctx, "agent turn failed", "chat_id", chatID, "error", promptErr)
		resolved = errorReply(promptErr)
	} else {
		resolved = brain.takeReply(chatID, threadID, active)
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
	if isTimedOut {
		brain.removeSlot(ctx, chatID, threadID)
		if _, err := brain.ensureSlot(ctx, chatID, threadID, true); err != nil {
			slog.ErrorContext(ctx, "could not reopen the session after a timeout", "chat_id", chatID, "error", err)
		}
	}
}

func errorReply(err error) resolvedReply {
	return resolvedReply{text: errorPrefix + failureText(err), format: chat.FormatPlain}
}

// failureText is the error of a failed turn, with the login hint before it when the error calls for one.
func failureText(err error) string {
	var refused *domain.DiscussionRefusedError
	if errors.As(err, &refused) {
		return refused.OperatorNotice()
	}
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
