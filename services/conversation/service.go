// Package conversation connects the Telegram updates of the allowed senders to the brain.
package conversation

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	attachmentcommand "telebrain/application/attachment/command"
	memorycommand "telebrain/application/memory/command"
	memoryquery "telebrain/application/memory/query"
	projectcommand "telebrain/application/project/command"
	projectquery "telebrain/application/project/query"
	domain "telebrain/domain/agent"
	"telebrain/domain/agenthome"
	"telebrain/domain/attachment"
	"telebrain/domain/chat"
	"telebrain/domain/command"
	"telebrain/domain/hometopic"
	onboardingdomain "telebrain/domain/onboarding"
	"telebrain/domain/relay"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/brain"
	coworkerservice "telebrain/services/coworker"
	"telebrain/services/downloads"
	"telebrain/services/mcp"
	"telebrain/services/scheduler"
	"telebrain/services/telegram"
)

const (
	drainTimeout = 60 * time.Second
	// exitDrainTimeout is how long running turns may finish when the whole process is ending.
	exitDrainTimeout = 3 * time.Second
	mcpHost          = "127.0.0.1"
	handleFailure    = "處理這則訊息時出錯："
	commandPrefix    = "/"
	closeTimeout     = 10 * time.Second
)

// Workdir is the empty directory agent sessions run in.
type Workdir string

// Service runs the brain for the saved configuration.
type Service struct {
	// lockdown is what /lockdown pauses.
	lockdown       ExternalLockdown
	resolver       domain.Resolver
	sessionReader  brain.SessionReader
	sessionWriter  brain.SessionWriter
	replies        *relay.Relay
	memories       brain.MemoryReader
	summaryWriter  brain.SummaryWriter
	memoryCommands MemoryCommands
	projects       ProjectCommands
	sessionDeleter brain.SessionDeleter
	audit          brain.AuditWriter
	scheduler      SchedulerStarter
	downloads      Downloads
	notifier       *MemoryNotifier
	workdir        Workdir
	buttons        ButtonHandler
	discussion     *Discussion
	heartbeat      HeartbeatSetup
	followups      FollowupSetup
	coworkers      CoworkerSetup
	studios        StudioSetup
	// homes are where the sessions of every agent run.
	homes agenthome.Homes
	// current is the brain of the running service, nil while it is stopped.
	current atomic.Pointer[brain.Brain]
	// turns, when set, is told how the brain turns end.
	turns onboardingdomain.TurnRecorder
	// topics, when set, is told the topics seen in the home group.
	topics *chat.TopicRecord
}

// RecordTopics sets where the topics of the home group are noted and returns the service; call it before Start.
func (service *Service) RecordTopics(record *chat.TopicRecord) *Service {
	service.topics = record
	return service
}

// RecordTurns sets what is told how the brain turns end and returns the service; call it before Start.
func (service *Service) RecordTurns(recorder onboardingdomain.TurnRecorder) *Service {
	service.turns = recorder
	return service
}

// MemoryCommands are the memory use cases the /remember command runs.
type MemoryCommands struct {
	Add    *memorycommand.AddMemory
	Update *memorycommand.UpdateMemory
	Remove *memorycommand.RemoveMemory
	List   *memoryquery.ListVisibleMemories
}

// ProjectCommands are the project use cases the brain and the /project command run.
type ProjectCommands struct {
	List   *projectquery.ListProjects
	Create *projectcommand.CreateProject
	// SetWritable and Remove serve /project writable and /project remove.
	SetWritable *projectcommand.SetProjectWritable
	Remove      *projectcommand.RemoveProject
}

// Downloads are the collaborators of the documents users upload. A service without Records ignores the documents;
// one without Sweep never cleans the downloaded files.
type Downloads struct {
	// Records stores the download records.
	Records attachment.Repository
	// Sweep deletes the files whose retention is over.
	Sweep SweepStarter
	// Oversized fetches the documents the bot API refuses for their size through the user account; without it those
	// downloads fail.
	Oversized OversizedFallback
}

// OversizedFallback gives the fallback of a bot account, whose id botUserID reports (0 before it is known).
type OversizedFallback interface {
	For(botUserID func() int64) attachment.Fallback
}

// SweepStarter runs the download sweep of the running configuration; the returned function stops it.
type SweepStarter interface {
	Start(ctx context.Context, options downloads.Options) (stop func())
}

// SchedulerStarter runs the scheduler of the running configuration; the returned function stops it.
type SchedulerStarter interface {
	Start(ctx context.Context, options scheduler.Options) (stop func())
}

// ButtonHandler answers the presses of the inline buttons of the bot's messages.
type ButtonHandler interface {
	HandleButtonPress(ctx context.Context, bot *telegram.Client, allowlist *telegram.Allowlist, query telegram.CallbackQuery)
}

// NewService creates the service; buttons may be nil, then button presses are ignored.
func NewService(
	resolver domain.Resolver,
	sessionReader brain.SessionReader,
	sessionWriter brain.SessionWriter,
	replies *relay.Relay,
	memories brain.MemoryReader,
	summaryWriter brain.SummaryWriter,
	memoryCommands MemoryCommands,
	projects ProjectCommands,
	sessionDeleter brain.SessionDeleter,
	audit brain.AuditWriter,
	scheduler SchedulerStarter,
	downloads Downloads,
	notifier *MemoryNotifier,
	workdir Workdir,
	buttons ButtonHandler,
	discussion *Discussion,
	heartbeat HeartbeatSetup,
	followups FollowupSetup,
	homes agenthome.Homes,
) *Service {
	return &Service{
		resolver: resolver, sessionReader: sessionReader, sessionWriter: sessionWriter, replies: replies,
		memories: memories, summaryWriter: summaryWriter, memoryCommands: memoryCommands, projects: projects, sessionDeleter: sessionDeleter, audit: audit, scheduler: scheduler, downloads: downloads, notifier: notifier, workdir: workdir, buttons: buttons, discussion: discussion, heartbeat: heartbeat, followups: followups, homes: homes,
	}
}

// WithExternalLockdown sets what the /lockdown command pauses and returns service.
func (service *Service) WithExternalLockdown(lockdown ExternalLockdown) *Service {
	service.lockdown = lockdown
	return service
}

// Working tells whether the running brain is answering in a conversation or topic, and whether it is discussing an
// advice.
func (service *Service) Working() (conversation, advice bool) {
	running := service.current.Load()
	if running == nil {
		return false, false
	}
	return running.Working()
}

// EndProviderSessions ends the live sessions of the conversations whose agent runs on one of the AI Providers; nothing
// happens while no brain runs.
func (service *Service) EndProviderSessions(ctx context.Context, providerIDs map[int64]bool) {
	if running := service.current.Load(); running != nil {
		running.EndProviderSessions(ctx, providerIDs)
	}
}

// adviceDiscussion is how the brain finds the advice a reply belongs to, or nil without the advice discussion.
func (service *Service) adviceDiscussion() brain.AdviceDiscussion {
	if service.discussion == nil || service.discussion.Advice == nil {
		return nil
	}
	return service.discussion.Advice
}

// homeRules makes the gate of a session in the home of an agent: its accessible projects count when the service has
// the project use cases.
func (service *Service) homeRules(agents map[string]settingsdomain.AgentConfig) func(string, string) *brain.HomeGate {
	var lister brain.ProjectLister
	if service.projects.List != nil {
		lister = service.projects.List
	}
	return func(agentName, home string) *brain.HomeGate {
		var accessible []int64
		if ids := agents[agentName].Projects; ids != nil {
			accessible = *ids
		}
		return brain.NewHomeGate(home, accessible, lister, service.audit)
	}
}

// accessNote tells new sessions what their agent may use, or is nil when the service has no project use cases.
func (service *Service) accessNote(agents map[string]settingsdomain.AgentConfig) func(context.Context, string, string) string {
	if service.projects.List == nil {
		return nil
	}
	return brain.AccessNote(service.projects.List, agents)
}

// attachmentReceiver downloads the documents of messages through client, or is nil when the service keeps no
// download records.
func (service *Service) attachmentReceiver(client *telegram.Client) brain.AttachmentReceiver {
	if service.downloads.Records == nil {
		return nil
	}
	receive := attachmentcommand.NewReceiveDocument(telegram.NewFileFetcher(client), service.downloads.Records, time.Now)
	if service.downloads.Oversized != nil {
		receive = receive.WithFallback(service.downloads.Oversized.For(client.BotUserID))
	}
	return receive
}

// Start polls the bot for updates and gives the allowed messages to a new brain. The returned stop function
// ends the polling, waits for the running turns and ends the agent sessions; polling also ends with parent.
func (service *Service) Start(parent context.Context, config settingsdomain.Config, client *telegram.Client, botUsername string) (stop func()) {
	ctx, cancel := context.WithCancel(parent)
	messenger := telegram.NewMessenger(client)
	tools := make([]string, 0)
	for _, tool := range mcp.ToolNames() {
		tools = append(tools, mcp.PermissionTitles(tool)...)
	}
	rules := service.homeRules(config.Agents)
	toolServer := domain.MCPServer{Name: mcp.ServerName, URL: fmt.Sprintf("http://%s:%d/mcp", mcpHost, config.MCP.Port), Token: config.MCP.Token}
	conversationBrain := brain.New(brain.Options{
		Messenger: messenger, Resolver: service.resolver,
		SessionReader: service.sessionReader, SessionWriter: service.sessionWriter, Replies: service.replies,
		Memories: service.memories, SummaryWriter: service.summaryWriter,
		AccessNote: service.accessNote(config.Agents),
		Topics:     messenger, Files: messenger, SessionDeleter: service.sessionDeleter, Attachments: service.attachmentReceiver(client),
		Brain: config.Brain, Agents: config.Agents, GroupID: config.Chat.GroupID, HomeThreadID: config.Chat.HomeThreadID,
		Home: brain.AgentHomes(service.homes, config.Agents), Turns: service.turns,
		MCPServers: []domain.MCPServer{toolServer}, AdviceMCPServers: service.discussion.mcpServers(toolServer),
		HeartbeatAccess: service.heartbeatAccess(toolServer, rules, service.accessNote(config.Agents)),
		Advice:          service.adviceDiscussion(), Followups: service.followups.Notices, Studios: service.studios.Notices,
		HomeMessages: service.studios.HomeMessages, AdminID: strconv.FormatInt(config.Chat.AdminID, 10),
		Gate: brain.NewToolGate(tools).WithAudit(service.audit), HomeGate: func(agentName, home string) domain.PermissionGate { return rules(agentName, home) },
	})

	stopScheduler := func() {}
	if service.scheduler != nil {
		stopScheduler = service.scheduler.Start(ctx, scheduler.Options{
			PollInterval: time.Duration(config.Scheduler.PollIntervalSeconds) * time.Second,
			MaxLateness:  time.Duration(config.Scheduler.MaxLatenessMinutes) * time.Minute, Messenger: messenger, Files: messenger,
			Home: brain.AgentHomes(service.homes, config.Agents), AccessNote: service.accessNote(config.Agents),
			Rules:          func(agentName, home string) scheduler.RunRules { return rules(agentName, home) },
			MCPServer:      domain.MCPServer{Name: mcp.ServerName, URL: fmt.Sprintf("http://%s:%d/mcp", mcpHost, config.MCP.Port), Token: config.MCP.Token},
			AllowedTitles:  permissionTitles(mcp.ShortLivedTools(false)),
			FollowupTitles: permissionTitles(mcp.ShortLivedTools(true)),
			Refuses:        func(chatID int64) bool { return config.Chat.Allowed[chatID].IsCoworker() },
		})
	}
	stopStudios := service.startStudios(ctx, toolServer, conversationBrain, conversationBrain.ClaimHandover, conversationBrain.ClaimStop, service.decisionNotice(config, client))
	stopHomePrune := service.startHomePrune(ctx)
	stopSweep := func() {}
	if service.downloads.Sweep != nil {
		stopSweep = service.downloads.Sweep.Start(ctx, downloads.Options{})
	}
	service.current.Store(conversationBrain)
	detachNotifier := service.notifier.Attach(conversationBrain)
	detachFollowups := func() {}
	if service.followups.Notifier != nil {
		detachFollowups = service.followups.Notifier.Attach(conversationBrain)
	}
	commands := NewCommands(conversationBrain, conversationBrain, conversationBrain, conversationBrain, enabledAgentNames(config.Agents), service.notifier, service.memoryCommands.Add, service.memoryCommands.Update, service.memoryCommands.Remove, service.memoryCommands.List, service.projects).WithAssistantName(config.Brain.AssistantName()).WithLockdown(service.lockdown)
	adminID := strconv.FormatInt(config.Chat.AdminID, 10)
	var turns sync.WaitGroup
	allowlist := telegram.NewAllowlist(config.Chat)
	coworkers := service.startCoworkers(ctx, config, client, toolServer)
	// handle runs a message; what is sent meanwhile for it goes to the topic place of a split home chat.
	handle := func(message chat.IncomingMessage, requireMention bool, place hometopic.Kind) {
		turns.Add(1)
		go func() {
			defer turns.Done()
			turnCtx := context.WithoutCancel(ctx)
			if place != "" {
				turnCtx = hometopic.To(turnCtx, place)
			}
			if coworkers != nil && coworkers.HandleOwnerReply(turnCtx, message) {
				return
			}
			route(turnCtx, conversationBrain, commands, messenger, adminID, requireMention, message)
		}()
	}
	dispatcher := telegram.NewDispatcher(allowlist, botUsername, func(message chat.IncomingMessage) {
		requireMention := false
		if access, isAllowed := allowedAccess(config, message.ConversationID); isAllowed {
			requireMention = access.RequireMention
		}
		handle(message, requireMention, message.HomeTopic)
	})
	dispatcher.SplitHome(client.HomeRouter())
	if service.topics != nil {
		dispatcher.RecordTopics(config.Chat.GroupID, service.topics.Record)
	}
	if coworkers != nil {
		dispatcher.OnCoworker(func(message chat.IncomingMessage, senderName string) {
			turns.Add(1)
			go func() {
				defer turns.Done()
				coworkers.Handle(context.WithoutCancel(ctx), message, senderName)
			}()
		})
	}
	stopHeartbeat := service.startHeartbeat(ctx, conversationBrain)
	detachDiscussion := func() {}
	if service.discussion != nil {
		detachDiscussion = service.discussion.attach(runningBrain{brain: conversationBrain, client: client, deliver: func(message chat.IncomingMessage) { handle(message, false, hometopic.Inbox) }})
	}
	dispatcher.OnCallback(func(query telegram.CallbackQuery) {
		turns.Add(1)
		go func() {
			defer turns.Done()
			switch {
			case coworkers != nil && strings.HasPrefix(query.Data, coworkerservice.ButtonPrefix):
				coworkers.Press(context.WithoutCancel(ctx), query)
			case service.buttons != nil:
				service.buttons.HandleButtonPress(context.WithoutCancel(ctx), client, allowlist, query)
			}
		}()
	})
	polling := make(chan struct{})
	go func() {
		defer close(polling)
		client.Poll(ctx, dispatcher.Handle)
	}()

	return func() {
		drain := drainTimeout
		if parent.Err() != nil {
			drain = exitDrainTimeout
		}
		cancel()
		<-polling
		dispatcher.Close()
		drained := make(chan struct{})
		go func() {
			turns.Wait()
			close(drained)
		}()
		select {
		case <-drained:
		case <-time.After(drain):
			slog.Warn("running turns did not finish before shutdown")
		}
		detachDiscussion()
		stopHeartbeat()
		stopScheduler()
		stopStudios()
		stopHomePrune()
		stopSweep()
		detachNotifier()
		detachFollowups()
		service.notifier.Wait()
		closeCtx, cancel := context.WithTimeout(context.Background(), closeTimeout)
		defer cancel()
		conversationBrain.Close(closeCtx)
		if coworkers != nil {
			coworkers.Close(closeCtx)
		}
	}
}

func allowedAccess(config settingsdomain.Config, conversationID string) (settingsdomain.ChatAccess, bool) {
	for chatID, access := range config.Chat.Allowed {
		if fmt.Sprint(chatID) == conversationID {
			return access, true
		}
	}
	return settingsdomain.ChatAccess{}, false
}

// MessageHandler takes the messages the brain should answer.
type MessageHandler interface {
	Handle(ctx context.Context, message chat.IncomingMessage) error
}

// CommandRunner runs a slash command and answers with the text to reply with.
type CommandRunner interface {
	Run(ctx context.Context, message chat.IncomingMessage) string
}

// route runs a slash command of the admin and replies with its result; a command of anyone else is dropped.
// Any other message goes to handler, except a group message that does not mention the bot where a mention
// is required. A failure of handler is reported in the chat of the message.
func route(
	ctx context.Context,
	handler MessageHandler,
	runner CommandRunner,
	messenger chat.Messenger,
	adminID string,
	requireMention bool,
	message chat.IncomingMessage,
) {
	if command.LooksLikeCommand(message.Text) {
		if message.SenderID != adminID {
			slog.WarnContext(ctx, "dropped a slash command of a user who is not the admin", "chat_id", message.ConversationID, "sender", message.SenderID)
			return
		}
		commandCtx, release := chat.WithAfterReply(ctx)
		reply(commandCtx, messenger, message, runner.Run(commandCtx, message))
		release()
		return
	}
	if message.IsGroup && !message.Mentioned && requireMention {
		slog.DebugContext(ctx, "ignored a group message without a mention", "chat_id", message.ConversationID)
		return
	}
	if err := handler.Handle(ctx, message); err != nil {
		slog.ErrorContext(ctx, "could not handle the message", "chat_id", message.ConversationID, "error", err)
		reply(ctx, messenger, message, failureReply(err))
	}
}

// failureReply is what the chat is told when its message could not be handled.
func failureReply(err error) string {
	return handleFailure + err.Error()
}

// reply sends text to the conversation of message.
func reply(ctx context.Context, messenger chat.Messenger, message chat.IncomingMessage, text string) {
	_, err := messenger.Send(ctx, chat.SendRequest{ChatID: message.ConversationID, ThreadID: message.ThreadID, Text: text, Format: chat.FormatPlain})
	if err != nil {
		slog.WarnContext(ctx, "could not send a reply", "chat_id", message.ConversationID, "error", err)
	}
}

// enabledAgentNames are the names of the enabled agents.
func enabledAgentNames(agents map[string]settingsdomain.AgentConfig) []string {
	names := make([]string, 0, len(agents))
	for name, agent := range agents {
		if agent.Enabled {
			names = append(names, name)
		}
	}
	return names
}

// permissionTitles are the titles agent CLIs show when they ask to call one of the tools.
func permissionTitles(tools []string) []string {
	var titles []string
	for _, tool := range tools {
		titles = append(titles, mcp.PermissionTitles(tool)...)
	}
	return titles
}
