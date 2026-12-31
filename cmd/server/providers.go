package servercmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	mcpclientcommand "telebrain/application/mcpclient/command"
	agenthomectrl "telebrain/controllers/agenthome"
	mcpclientctrl "telebrain/controllers/mcpclient"
	agenthomedomain "telebrain/domain/agenthome"
	"time"

	auditcommand "telebrain/application/audit/command"
	brainquery "telebrain/application/brain/query"
	followupcommand "telebrain/application/followup/command"
	followupquery "telebrain/application/followup/query"
	inboxcommand "telebrain/application/inbox/command"
	inboxquery "telebrain/application/inbox/query"
	memorycommand "telebrain/application/memory/command"
	memoryquery "telebrain/application/memory/query"
	projectcommand "telebrain/application/project/command"
	projectquery "telebrain/application/project/query"
	scheduling "telebrain/application/schedule"
	schedulecommand "telebrain/application/schedule/command"
	schedulequery "telebrain/application/schedule/query"
	appscheduledraft "telebrain/application/scheduledraft"
	todocommand "telebrain/application/todo/command"
	todosyncquery "telebrain/application/todosync/query"
	userclientcommand "telebrain/application/userclient/command"
	userclientquery "telebrain/application/userclient/query"
	"telebrain/cmd/rdbms/migrate"
	brainctrl "telebrain/controllers/brain"
	calendarctrl "telebrain/controllers/calendar"
	changelogctrl "telebrain/controllers/changelog"
	eventsctrl "telebrain/controllers/events"
	followupctrl "telebrain/controllers/followup"
	heartbeatctrl "telebrain/controllers/heartbeat"
	hometopicsctrl "telebrain/controllers/hometopics"
	inboxctrl "telebrain/controllers/inbox"
	logsctrl "telebrain/controllers/logs"
	"telebrain/controllers/middleware"
	modelsctrl "telebrain/controllers/models"
	onboardingctrl "telebrain/controllers/onboarding"
	portcheckctrl "telebrain/controllers/portcheck"
	scheduledraftctrl "telebrain/controllers/scheduledraft"
	selfupdatectrl "telebrain/controllers/selfupdate"
	setupctrl "telebrain/controllers/setup"
	statusctrl "telebrain/controllers/status"
	studioctrl "telebrain/controllers/studio"
	testticksctrl "telebrain/controllers/testticks"
	usagectrl "telebrain/controllers/usage"
	viewsctrl "telebrain/controllers/views"
	"telebrain/database/repository"
	domainagent "telebrain/domain/agent"
	attachmentdomain "telebrain/domain/attachment"
	"telebrain/domain/event"
	heartbeatdomain "telebrain/domain/heartbeat"
	homemessagedomain "telebrain/domain/homemessage"
	"telebrain/domain/hometopic"
	inboxdomain "telebrain/domain/inbox"
	"telebrain/domain/mcpclient"
	modelcatalogdomain "telebrain/domain/modelcatalog"
	"telebrain/domain/relay"
	runtimedomain "telebrain/domain/runtime"
	scheduledomain "telebrain/domain/schedule"
	settingsdomain "telebrain/domain/settings"
	studiodomain "telebrain/domain/studio"
	tododomain "telebrain/domain/todo"
	todosyncdomain "telebrain/domain/todosync"
	userclientdomain "telebrain/domain/userclient"
	"telebrain/environment"
	"telebrain/routers"
	agentservice "telebrain/services/agent"
	agenthomeservice "telebrain/services/agenthome"
	"telebrain/services/brain"
	"telebrain/services/conversation"
	"telebrain/services/desktop/selfupdate"
	"telebrain/services/events"
	"telebrain/services/heartbeat"
	inboxservice "telebrain/services/inbox"
	"telebrain/services/mcp"
	"telebrain/services/mcpgateway"
	reminderservice "telebrain/services/reminder"
	scheduledraftservice "telebrain/services/scheduledraft"
	"telebrain/services/scheduler"
	studioservice "telebrain/services/studio"
	"telebrain/services/supervisor"
	"telebrain/services/telegram"
	todosyncservice "telebrain/services/todosync"
	userclientservice "telebrain/services/userclient"
	"telebrain/views"

	"pkg/rdbms"
	"pkg/taipei"

	"gorm.io/gorm"
)

// provideDatabase opens the SQLite file, applies the schema and returns the close function.
func provideDatabase(ctx context.Context, options environment.Options) (*gorm.DB, func(), error) {
	db, err := rdbms.Open(ctx, options.DBPath)
	if err != nil {
		return nil, nil, err
	}
	if err := migrate.Run(ctx, db, os.Stdout); err != nil {
		_ = rdbms.Close(db)
		return nil, nil, fmt.Errorf("migrate %s: %w", options.DBPath, err)
	}
	return db, func() { _ = rdbms.Close(db) }, nil
}

func provideSupervisorDependencies(
	repository settingsdomain.Repository,
	state *supervisor.State,
	gate *supervisor.ApplyGate,
	console *routers.Console,
	miniApp *routers.MiniApp,
	externalMCP *mcpgateway.Service,
	conversationService supervisor.Conversation,
	sync supervisor.SyncStarter,
	userClient supervisor.UserClientStarter,
	inbox supervisor.InboxStarter,
	interestFeed *schedulecommand.SeedInterestFeed,
	brainInfo *brainquery.GetBrainInfo,
	homeTopics hometopic.Repository,
	telegramBaseURL TelegramBaseURL,
	output io.Writer,
) supervisor.Dependencies {
	return supervisor.Dependencies{
		Repository:      repository,
		State:           state,
		Gate:            gate,
		Console:         console,
		MiniApp:         miniApp,
		ExternalMCP:     externalMCP,
		Conversation:    conversationService,
		Sync:            sync,
		UserClient:      userClient,
		Inbox:           inbox,
		InterestFeed:    interestFeed,
		BrainInfo:       brainInfo,
		HomeTopics:      homeTopics,
		TelegramBaseURL: string(telegramBaseURL),
		Output:          output,
	}
}

// provideLoginFactory creates the MTProto side of each user-account login.
func provideLoginFactory() userclientdomain.LoginFactory { return userclientservice.NewLogin }

// provideUserClientSession is where a login saves the account session, beside the database.
func provideUserClientSession(options environment.Options, settings settingsdomain.Repository, userClient settingsdomain.UserClientStore, pending *userclientdomain.Pending, hub *userclientdomain.Hub) userclientcommand.Session {
	return userclientcommand.Session{Path: userclientservice.SessionPath(options.DBPath), Settings: settings, UserClient: userClient, Pending: pending, Authorized: hub.NoteLogin}
}

// provideUserClientSource is what the user-client status and the recent dialogs are read from.
func provideUserClientSource(options environment.Options, settings settingsdomain.Repository, pending *userclientdomain.Pending, hub *userclientdomain.Hub) userclientquery.Source {
	return userclientquery.Source{
		SessionPath: userclientservice.SessionPath(options.DBPath), Settings: settings, Sessions: userclientservice.SessionFiles{}, Pending: pending, Hub: hub,
	}
}

// provideInboxRoot is the inbox directory under the brain working directory.
func provideInboxRoot(workdir conversation.Workdir) inboxservice.Root {
	return inboxservice.Root(filepath.Join(string(workdir), "inbox"))
}

// provideInboxCapture creates the consumer that stores the messages the inbox listens to.
func provideInboxCapture(options environment.Options, settings settingsdomain.Repository, store *inboxservice.Store, outbound inboxdomain.OutboundRepository, feed InboxFeedURL) *inboxservice.Capture {
	return &inboxservice.Capture{
		Settings: settings, Sessions: userclientservice.SessionFiles{}, SessionPath: userclientservice.SessionPath(options.DBPath),
		FeedOverride: feed.URL != nil, Store: store, Auto: outbound,
	}
}

// provideInboxGate decides whether the inbox is active for a configuration.
func provideInboxGate(options environment.Options, feed InboxFeedURL) inboxservice.Gate {
	return inboxservice.Gate{Sessions: userclientservice.SessionFiles{}, SessionPath: userclientservice.SessionPath(options.DBPath), FeedOverride: feed.URL != nil}
}

// provideInboxClassifier asks the analysis agent of the inbox whether messages are requests.
func provideInboxClassifier(resolver domainagent.Resolver, settings settingsdomain.Repository) *inboxservice.AgentClassifier {
	return &inboxservice.AgentClassifier{
		Resolver: resolver,
		AgentName: func(ctx context.Context) (string, error) {
			result, err := settings.Load(ctx)
			if err != nil {
				return "", err
			}
			return result.Config.AnalysisAgentName(), nil
		},
	}
}

// provideAdviceAnalyzer runs the advice and habit turns on the analysis agent of the inbox.
func provideAdviceAnalyzer(resolver domainagent.Resolver, settings settingsdomain.Repository, hub *userclientdomain.Hub, now func() time.Time) *inboxservice.AgentAdviceAnalyzer {
	return &inboxservice.AgentAdviceAnalyzer{
		Resolver: resolver,
		Now:      now,
		Owner: func(ctx context.Context) inboxdomain.PromptOwner {
			operator := hub.Operator()
			owner := inboxdomain.PromptOwner{Name: operator.Name}
			if operator.Username != nil {
				owner.Username = *operator.Username
			}
			if result, err := settings.Load(ctx); err == nil {
				owner.Aliases = result.Config.Inbox.OwnerAliases
			}
			return owner
		},
		AgentName: func(ctx context.Context) (string, error) {
			result, err := settings.Load(ctx)
			if err != nil {
				return "", err
			}
			return result.Config.AnalysisAgentName(), nil
		},
	}
}

// provideHeartbeatController serves the heartbeat section of the settings page; the checklist lives in the brain working directory.
func provideHeartbeatController(notices heartbeatdomain.NoticeStore, workdir conversation.Workdir, now func() time.Time) *heartbeatctrl.Controller {
	return heartbeatctrl.NewController(notices, string(workdir), now)
}

// provideChangelogController serves the release notes embedded in the executable.
func provideChangelogController() *changelogctrl.Controller {
	return changelogctrl.NewController(environment.Version, environment.Changelog)
}

// provideConsoleExtras gathers the controllers of the console routes that stand alone.
func provideConsoleExtras(followups *followupctrl.Controller, calendar *calendarctrl.Controller, heartbeat *heartbeatctrl.Controller, changelog *changelogctrl.Controller, models *modelsctrl.Controller, brain *brainctrl.Controller, ports *portcheckctrl.Controller, draft *scheduledraftctrl.Controller, setup *setupctrl.Controller, onboarding *onboardingctrl.Controller, feature todosyncdomain.FeatureSwitch, topics *hometopicsctrl.Controller, agents *agenthomectrl.Controller, updates *selfupdatectrl.Controller, mcpClients *mcpclientctrl.Controller, usage *usagectrl.Controller, studios *studioctrl.Controller, sendToken SendToken) routers.Extras {
	return routers.Extras{SendToken: string(sendToken), Followups: followups, Calendar: calendar, Heartbeat: heartbeat, Changelog: changelog, Models: models, Brain: brain, PortCheck: ports, ScheduleDraft: draft, Setup: setup, Onboarding: onboarding, SyncSwitch: feature, HomeTopics: topics, Agents: agents, Updates: updates, MCPClients: mcpClients, Usage: usage, Studios: studios}
}

// provideUpdates is the update of this build, disabled until the tray enables it; running work holds a restart back.
func provideUpdates(preferences settingsdomain.UpdatePreferences, conversations *conversation.Service, activity *scheduler.Activity, sync *todosyncservice.Runner) *selfupdate.Manager {
	return selfupdate.New(environment.Version(), preferences, func() string {
		running := selfupdate.Running{Sync: sync.IsRunning()}
		running.Conversation, running.Advice = conversations.Working()
		running.Schedule, running.Followup = activity.Running()
		return running.Name()
	})
}

// provideStatusController is the status API, which also tells about newer versions.
func provideStatusController(state *supervisor.State, updates *selfupdate.Manager) *statusctrl.Controller {
	return statusctrl.NewController(state).WithUpdates(updates)
}

// provideChatDetector detects the chats of a bot token for the first-run setup.
func provideChatDetector(telegramBaseURL TelegramBaseURL) *telegram.ChatDetector {
	return telegram.NewChatDetector(string(telegramBaseURL), telegram.DefaultDetectTimeout)
}

// provideBrainProber detects and shakes hands with the CLIs of the brain profiles.
func provideBrainProber(settings *repository.SettingsRepository) *agentservice.Prober {
	return agentservice.NewProber(agentservice.ProberOptions{Providers: settings})
}

// provideModelLister reads the model lists of the CLIs of the agent profiles.
func provideModelLister(settings *repository.SettingsRepository) *agentservice.ModelLister {
	return agentservice.NewModelLister(agentservice.ModelListerOptions{Providers: settings})
}

// provideScheduleDrafter asks the agent of the brain for a schedule draft.
func provideScheduleDrafter(resolver domainagent.Resolver) appscheduledraft.Drafter {
	return scheduledraftservice.AgentDrafter{Resolver: resolver}
}

// provideConnectorSuggester asks the agent of the brain, in a session without tools, for connector settings.
func provideConnectorSuggester(resolver domainagent.Resolver, settings settingsdomain.Repository) todosyncquery.Suggester {
	return todosyncservice.AgentSuggester{Resolver: resolver, Settings: settings}
}

// provideAwaitingAdvice is the advice repository of every reader of delivered advice; it waits for the delivery in
// flight of the runner, which itself works on the repository underneath.
func provideAwaitingAdvice(advice *repository.InboxAdviceRepository, runner *inboxservice.AdviceRunner) *inboxservice.AwaitingAdvice {
	return &inboxservice.AwaitingAdvice{AdviceRepository: advice, Delivery: runner}
}

// provideAdvicePhotos keeps the photos of the advice in inbox-media beside the database.
func provideAdvicePhotos(options environment.Options) *inboxservice.PhotoStore {
	return inboxservice.NewPhotoStore(filepath.Join(filepath.Dir(options.DBPath), "inbox-media"))
}

// provideAdviceRunner assembles the proactive advice; the bot it delivers through is attached when the bot is connected.
func provideAdviceRunner(advice *repository.InboxAdviceRepository, store *inboxservice.Store, analyzer inboxservice.AdviceAnalyzer, gate inboxservice.Gate, hub *userclientdomain.Hub, photos *inboxservice.PhotoStore, outbound inboxdomain.OutboundRepository, autoAsk *inboxservice.AutoAsker, todos *todocommand.CreateTodo, habits *inboxservice.OwnerHabits, reminders *reminderservice.Delivery, now func() time.Time) *inboxservice.AdviceRunner {
	return &inboxservice.AdviceRunner{Outbound: outbound, AutoAsk: autoAsk, Todos: todos, OwnerHabits: habits, Reminders: reminders,
		Repo: advice, Store: store, Analyzer: analyzer, Gate: gate, Topics: userclientservice.TopicTitles{Hub: hub}, Chats: inboxservice.HubTitles{Hub: hub},
		Photos: photos, Account: userclientservice.PhotoDownloads{Hub: hub}, Now: now,
	}
}

// provideOwnerHabits reads the adopted habits for the advice prompts.
func provideOwnerHabits(habits *repository.InboxHabitRepository, settings settingsdomain.Repository, now func() time.Time) *inboxservice.OwnerHabits {
	return &inboxservice.OwnerHabits{Repo: habits, Settings: settings, Now: now}
}

// provideAutoAsker assembles automatic asking. It reads the advice repository itself rather than the awaiting one, which waits
// for the runner this is part of.
func provideAutoAsker(advice *repository.InboxAdviceRepository, outbound *repository.InboxAdviceOutboundRepository, sender userclientdomain.Sender, store *inboxservice.Store, settings settingsdomain.Repository, now func() time.Time) *inboxservice.AutoAsker {
	return &inboxservice.AutoAsker{Facts: advice, Advice: advice, Outbound: outbound, Counts: outbound, Sender: sender, Store: store, Settings: settings, Now: now}
}

// provideTestTicks serves the routes that run one advice tick on demand when they are enabled.
func provideTestTicks(enabled TestTickTriggers, runner *inboxservice.AdviceRunner, beat *heartbeat.Handle, settings settingsdomain.Repository, runtime runtimedomain.StatusProvider) *testticksctrl.Controller {
	return testticksctrl.NewController(enabled.Enabled, runner, beat, settings, runtime)
}

// provideHeartbeatSetup is what the conversation service runs the heartbeat with.
func provideHeartbeatSetup(settings settingsdomain.Repository, handle *heartbeat.Handle, source heartbeatdomain.Source, notices heartbeatdomain.NoticeStore, runs *mcp.RunRegistry, reminders *reminderservice.Delivery) conversation.HeartbeatSetup {
	return conversation.HeartbeatSetup{Settings: settings, Handle: handle, Source: source, Notices: notices, Runs: runs, Reminders: reminders}
}

// provideGeneralTools serves the datetime, project, send_file and heartbeat tools; the heartbeat checklist lives in the
// brain working directory.
func provideGeneralTools(settings settingsdomain.Repository, projects mcp.ProjectLister, propose mcp.ProjectProposer, files mcp.FileQueue, now func() time.Time, workdir conversation.Workdir) *mcp.GeneralTools {
	return mcp.NewGeneralTools(projects, propose, files, now).WithHeartbeat(string(workdir)).Refusing(scheduling.NewSettingsReader(settings))
}

// provideExternalGateway serves the outside AI clients with the tools of the external handler.
func provideExternalGateway(todos *mcp.TodoTools, memories *mcp.MemoryTools, general *mcp.GeneralTools, clients mcpclient.Repository) *mcpgateway.Service {
	return mcpgateway.NewService(clients, func(salutation string) http.Handler {
		return mcp.NewExternalHandler(todos, memories, general, clients, salutation, time.Now)
	})
}

// provideManageMCPClients changes the outside AI clients, which may be given the external tools only.
func provideManageMCPClients(clients mcpclient.Repository) *mcpclientcommand.ManageClients {
	return mcpclientcommand.NewManageClients(clients, mcp.ExternalTools(), time.Now)
}

// provideMessageTools serves send_message, which refuses coworker groups.
func provideMessageTools(queue mcp.ReplyQueue, settings *scheduling.SettingsReader) *mcp.MessageTools {
	return mcp.NewMessageTools(queue).Refusing(settings)
}

// provideInboxTools serves the inbox_* tools of the brain, with the advice discussion tools.
func provideInboxTools(
	settings settingsdomain.Repository, digest mcp.DigestRunner, summaries mcp.SummaryReader,
	propose *inboxcommand.ProposeAdvice, adopt *inboxcommand.AdoptAdviceDraft, dismiss *inboxcommand.DismissAdvice,
	read *inboxquery.ReadAdvice,
) *mcp.InboxTools {
	return mcp.NewInboxTools(settings, digest, summaries).WithAdvice(mcp.AdviceTools{Propose: propose, Adopt: adopt, Dismiss: dismiss, Read: read})
}

// provideDiscussion is the running brain as the advice discussion sees it; the brain finds the advice a reply belongs
// to through the repository.
func provideDiscussion(advice inboxdomain.AdviceRepository, sessions *repository.InboxAdviceRepository, runner *inboxservice.AdviceRunner, photos *inboxservice.PhotoStore, outbound inboxdomain.OutboundRepository, runs *mcp.RunRegistry, now func() time.Time) *conversation.Discussion {
	return &conversation.Discussion{Advice: &inboxservice.Discussion{Repo: advice, Sessions: sessions, Delivery: runner, Photos: photos, Outbound: outbound, Now: now}, Tokens: runs}
}

// provideAdviceThread reads the discussion of an advice with the sends from the owner's account.
func provideAdviceThread(advice inboxdomain.AdviceRepository, port inboxdomain.DiscussionPort, outbound inboxdomain.OutboundRepository, records inboxdomain.RecordFinder) *inboxcommand.GetAdviceThread {
	return inboxcommand.NewGetAdviceThread(advice, port).WithSend(outbound, records)
}

// provideInboxTitles resolves chat titles from the dialogs of the user client.
func provideInboxTitles(hub *userclientdomain.Hub) inboxservice.Titles {
	return inboxservice.HubTitles{Hub: hub}
}

// provideDigest assembles the inbox digest; the bot it reports to is attached when the bot is connected.
func provideDigest(
	store *inboxservice.Store,
	surfaced inboxservice.SurfacedSources,
	root inboxservice.Root,
	candidates inboxdomain.CandidateRepository,
	processed inboxdomain.ProcessedRepository,
	state inboxdomain.DigestStateRepository,
	settings settingsdomain.Repository,
	classifier inboxservice.Classifier,
	titles inboxservice.Titles,
	gate inboxservice.Gate,
	reminders *reminderservice.Delivery,
	now func() time.Time,
) *inboxservice.Digest {
	summarizer, _ := classifier.(inboxservice.TopicSummarizer)
	return &inboxservice.Digest{
		Store: store, Root: root, Candidates: candidates, Processed: processed, State: state, Settings: settings,
		Classifier: classifier, Summarizer: summarizer, Surfaced: surfaced, Titles: titles, Gate: gate, Reminders: reminders, Now: now,
	}
}

// provideInboxService runs the digest in the background of a running configuration.
func provideInboxService(digest *inboxservice.Digest, root inboxservice.Root, state inboxdomain.DigestStateRepository, advice *inboxservice.AdviceRunner, habits *inboxservice.HabitRunner, hub *userclientdomain.Hub) *inboxservice.Service {
	return &inboxservice.Service{Digest: digest, Root: root, State: state, Advice: advice, Habits: habits,
		UserConnected: func() bool { return hub.Live() != nil }}
}

// provideHabitRunner assembles the daily habit run; the bot it sends through is attached when the bot is connected.
func provideHabitRunner(habits *repository.InboxHabitRepository, analyzer *inboxservice.AgentAdviceAnalyzer, settings settingsdomain.Repository, publisher event.Publisher, reminders *reminderservice.Delivery, now func() time.Time) *inboxservice.HabitRunner {
	return &inboxservice.HabitRunner{Repo: habits, Analyzer: analyzer, Settings: settings, Publisher: publisher, Reminders: reminders, Now: now}
}

// provideInboxButtons answers the presses of the confirmation buttons.
func provideInboxButtons(add *inboxcommand.AddCandidate, dismiss *inboxcommand.DismissCandidate, accept *inboxcommand.AcceptAdvice, dismissAdvice *inboxcommand.DismissAdvice, saveMemo *inboxcommand.SaveAdviceMemo, advice inboxdomain.AdviceRepository, autoAsk *inboxservice.AutoAsker, habits *inboxservice.HabitRunner, runner *inboxservice.AdviceRunner, send *inboxcommand.SendAdviceOutbound, settings settingsdomain.Repository) *inboxservice.Buttons {
	return &inboxservice.Buttons{Add: add, Dismiss: dismiss, Advice: advice, AdviceAccept: accept, AdviceDismiss: dismissAdvice, AdviceMemo: saveMemo, AutoAsk: autoAsk, Habits: habits,
		Tracking: runner, TrackingSend: send, Settings: settings}
}

// SendToken is the per-launch token the console page carries to send from the owner's account.
type SendToken string

// provideSendToken draws the token of this launch; it is handed only to the console page, never to an agent.
func provideSendToken() (SendToken, error) {
	token, err := middleware.NewSendToken()
	return SendToken(token), err
}

// provideOwnerSender sends from the account of the live user-client connection.
func provideOwnerSender(hub *userclientdomain.Hub) userclientdomain.Sender {
	return userclientservice.Sender{Hub: hub}
}

// provideInboxController serves the inbox routes, with the send from the owner's account and the tracking routes.
func provideInboxController(
	list *inboxquery.ListInbox,
	add *inboxcommand.AddCandidate, dismiss *inboxcommand.DismissCandidate, restore *inboxcommand.RestoreCandidate,
	acceptAdvice *inboxcommand.AcceptAdvice, dismissAdvice *inboxcommand.DismissAdvice, restoreAdvice *inboxcommand.RestoreAdvice,
	thread *inboxcommand.GetAdviceThread, send *inboxcommand.SendAdviceMessage, adopt *inboxcommand.AdoptAdviceDraft, discard *inboxcommand.DiscardAdviceProposal,
	reset *inboxcommand.ResetAdviceSession, photos *inboxquery.AdvicePhotos, saveMemo *inboxcommand.SaveAdviceMemo, setKind *inboxcommand.SetAdviceKind, related *inboxquery.RelatedAdvice, runtime runtimedomain.StatusProvider,
	sendAsOwner *inboxcommand.SendAdviceOutbound, saveTracking *inboxcommand.SaveAdviceTracking, runner *inboxservice.AdviceRunner,
) *inboxctrl.Controller {
	return inboxctrl.NewController(list, add, dismiss, restore, acceptAdvice, dismissAdvice, restoreAdvice, thread, send, adopt, discard, reset, photos, saveMemo, setKind, related, runtime).
		WithAdviceSend(sendAsOwner).WithTracking(saveTracking, runner)
}

// provideUserClientService creates the receive task of the user account: over MTProto, or over the inbox test feed when
// one is set. Every observed message is logged and offered to the inbox capture.
func provideUserClientService(
	options environment.Options,
	settings settingsdomain.Repository,
	hub *userclientdomain.Hub,
	disable *userclientcommand.DisableUserClient,
	capture *inboxservice.Capture,
	feed InboxFeedURL,
) *userclientservice.Service {
	path := userclientservice.SessionPath(options.DBPath)
	connect := userclientservice.NewConnector(path, userclientservice.SettingsCredentials(settings))
	if feed.URL != nil {
		connect = inboxservice.NewFeedConnector(feed.URL, inboxservice.FeedOptions{})
	}
	return &userclientservice.Service{
		Connect:      connect,
		Consumer:     userclientservice.Consumers{userclientservice.LogConsumer{Captured: capture.Captures}, capture},
		Hub:          hub,
		Settings:     settings,
		Sessions:     userclientservice.SessionFiles{},
		SessionPath:  path,
		Disabler:     disable,
		FeedOverride: feed.URL != nil,
	}
}

// provideLogs reads the log files beside the database.
func provideLogs(options environment.Options) *logsctrl.Controller {
	return logsctrl.NewController(environment.LogsDirectory(options.DBPath), taipei.Now)
}

// provideMiniApp is the route set of the Mini App listener over the embedded front end.
func provideMiniApp(console *routers.Console) *routers.MiniApp {
	return routers.NewMiniApp(console, views.FS)
}

// provideViews serves the embedded console front end.
func provideViews() *viewsctrl.Controller { return viewsctrl.NewController(views.FS) }

// provideClock returns the wall clock the todo use cases read the time from.
func provideClock() func() time.Time { return time.Now }

// provideEventHub creates the change-event hub with its default coalescing window and stops it on cleanup. Every
// committed write of the database publishes the topics of the tables it changed (events.PublishTableChanges).
func provideEventHub(db *gorm.DB) (*events.Hub, func(), error) {
	hub := events.NewHub(events.Options{})
	if err := rdbms.Observe(db, events.PublishTableChanges(hub)); err != nil {
		hub.Close()
		return nil, nil, fmt.Errorf("publish database changes: %w", err)
	}
	return hub, func() {
		_ = rdbms.Observe(db, nil)
		hub.Close()
	}, nil
}

// provideEventWatcher compares the runtime status, the brain information, the next-steps checklist and the newest
// log file once per second while an event stream is open and publishes status, brain, onboarding and logs when they
// changed.
func provideEventWatcher(hub *events.Hub, status runtimedomain.StatusProvider, brain *brainctrl.Controller, onboarding *onboardingctrl.Controller, updates *selfupdate.Manager, options environment.Options) *events.Watcher {
	currentBrain := func(ctx context.Context) (any, error) { return brain.Current(ctx) }
	currentChecklist := func(ctx context.Context) (any, error) { return onboarding.Current(ctx) }
	return events.NewWatcher(hub, hub.HasSubscribers,
		events.StatusSource(status), events.UpdateSource(updates.Available), events.BrainSource(currentBrain), events.OnboardingSource(currentChecklist),
		events.LogsSource(environment.LogsDirectory(options.DBPath)))
}

// provideEventsController creates the event stream controller with its default heartbeat.
func provideEventsController(hub *events.Hub) *eventsctrl.Controller {
	return eventsctrl.NewController(hub)
}

// provideAgentHomes resolves the default homes of the agents beside the database.
func provideAgentHomes(options environment.Options) (agenthomedomain.Homes, error) {
	database, err := filepath.Abs(options.DBPath)
	if err != nil {
		return agenthomedomain.Homes{}, fmt.Errorf("resolve %s: %w", options.DBPath, err)
	}
	return agenthomedomain.Homes{DatabasePath: database}, nil
}

const brainWorkdirName = ".brain"

// provideBrainWorkdir creates the empty directory next to the database that agent sessions run in.
func provideBrainWorkdir(options environment.Options) (conversation.Workdir, error) {
	database, err := filepath.Abs(options.DBPath)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", options.DBPath, err)
	}
	directory := filepath.Join(filepath.Dir(database), brainWorkdirName)
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return "", fmt.Errorf("create the brain working directory: %w", err)
	}
	return conversation.Workdir(directory), nil
}

// provideSchedulerDependencies gathers the use cases and ports the scheduler runs on.
func provideSchedulerDependencies(
	due *schedulequery.ListDue,
	get *schedulequery.GetSchedule,
	claim *schedulecommand.ClaimSchedule,
	record *schedulecommand.RecordScheduleRun,
	addAudit *auditcommand.AddAuditLog,
	trimAudit *auditcommand.TrimAuditLog,
	resolver domainagent.Resolver,
	replies *relay.Relay,
	runs scheduler.RunTokens,
	followupDue *followupquery.ListDueFollowups,
	followupGet *followupquery.GetFollowup,
	followupClaim *followupcommand.ClaimFollowup,
	followupAbandon *followupcommand.AbandonFollowup,
	activity *scheduler.Activity,
	threads scheduledomain.ThreadResolver,
) scheduler.Dependencies {
	return scheduler.Dependencies{
		Due: due, Get: get, Claim: claim, Record: record, Audit: addAudit, Trim: trimAudit, Resolver: resolver, Replies: replies, Runs: runs, Activity: activity, Threads: threads,
		Followups: scheduler.FollowupDependencies{Due: followupDue, Get: followupGet, Claim: followupClaim, Abandon: followupAbandon},
	}
}

// provideFollowupSetup is what the conversation service tells the brain the results of finished followups with.
func provideFollowupSetup(pending *followupquery.ListPendingNotices, marker *followupcommand.MarkFollowupNotified, notifier *conversation.FollowupNotifier) conversation.FollowupSetup {
	return conversation.FollowupSetup{Notices: brain.FollowupNotices{Pending: pending, Marker: marker}, Notifier: notifier}
}

// provideRemote creates the client of the external MCP servers.
func provideRemote() *todosyncservice.Remote { return todosyncservice.NewRemote(0) }

// provideOptionsFetcher creates the fetcher of the parameter options of connectors.
func provideOptionsFetcher(connectors todosyncdomain.ConnectorStore, options todosyncdomain.OptionStore, remote *todosyncservice.Remote) *todosyncservice.OptionsFetcher {
	return todosyncservice.NewOptionsFetcher(connectors, options, remote, nil)
}

// provideTodoSyncDependencies gathers the ports the todo sync engine runs on.
func provideTodoSyncDependencies(
	connectors todosyncdomain.ConnectorStore,
	settings todosyncdomain.SettingsStore,
	types tododomain.TypeRepository,
	links todosyncdomain.LinkStore,
	remote *todosyncservice.Remote,
	publisher event.Publisher,
	options *todosyncservice.OptionsFetcher,
	feature todosyncdomain.FeatureSwitch,
) todosyncservice.Dependencies {
	return todosyncservice.Dependencies{Connectors: connectors, Settings: settings, Types: types, Links: links, Remote: remote, Publisher: publisher, Options: options, Switch: feature}
}

// provideDownloads gathers what the conversation needs to keep and clean the documents users upload.
func provideDownloads(records attachmentdomain.Repository, sweep conversation.SweepStarter, hub *userclientdomain.Hub) conversation.Downloads {
	return conversation.Downloads{Records: records, Sweep: sweep, Oversized: userclientservice.DocumentFallback{Hub: hub}}
}

// provideProjectCommands gathers the project use cases the brain and the project command run.
func provideProjectCommands(
	list *projectquery.ListProjects,
	create *projectcommand.CreateProject,
	setWritable *projectcommand.SetProjectWritable,
	remove *projectcommand.RemoveProject,
) conversation.ProjectCommands {
	return conversation.ProjectCommands{List: list, Create: create, SetWritable: setWritable, Remove: remove}
}

// provideMemoryCommands gathers the memory use cases the remember command runs.
func provideMemoryCommands(
	add *memorycommand.AddMemory,
	update *memorycommand.UpdateMemory,
	remove *memorycommand.RemoveMemory,
	list *memoryquery.ListVisibleMemories,
) conversation.MemoryCommands {
	return conversation.MemoryCommands{Add: add, Update: update, Remove: remove, List: list}
}

// provideListInbox is the inbox listing, with the automatic questions each advice got.
func provideListInbox(settings settingsdomain.Repository, candidates inboxdomain.CandidateRepository, state inboxdomain.DigestStateRepository, advice inboxdomain.AdviceRepository, memories inboxquery.SavedMemories, outbound *repository.InboxAdviceOutboundRepository, now func() time.Time) *inboxquery.ListInbox {
	return inboxquery.NewListInbox(settings, candidates, state, advice, memories, now).WithAutoCounts(outbound)
}

// providePublishingStudioRepository is the studio repository that announces the studios topic after its writes.
func providePublishingStudioRepository(repo *repository.StudioRepository, publisher event.Publisher) *studioservice.PublishingRepository {
	return studioservice.NewPublishingRepository(repo, publisher)
}

// provideStudioDependencies gathers what the studio manager runs on.
func provideStudioDependencies(repo studiodomain.Repository, providers studioservice.Providers, runs *mcp.RunRegistry, files agenthomeservice.Files, catalog modelcatalogdomain.Repository, audit *auditcommand.AddAuditLog, home homemessagedomain.Repository, now func() time.Time) studioservice.Dependencies {
	return studioservice.Dependencies{Repo: repo, Providers: providers, Runs: runs, Files: files, Models: studioservice.CatalogModels{Catalog: catalog}, Audit: audit, HomeMessages: home, Now: now}
}

// provideStudioSetup is the studios the conversation service starts, the notices its brain is given and where the brain
// keeps the owner's messages of the main conversation.
func provideStudioSetup(service *studioservice.Service, notices *studioservice.Notices, home *repository.HomeMessageRepository, studios studiodomain.Repository, decisionNotices *repository.DecisionNoticeRepository) conversation.StudioSetup {
	return conversation.StudioSetup{Manager: service, Notices: brain.StudioNotices{Pending: notices, Marker: notices}, HomeMessages: home, Decisions: studios, DecisionNotices: decisionNotices}
}
