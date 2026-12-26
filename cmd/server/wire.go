//go:generate wire
//go:build wireinject

// go generate -x -tags wireinject telebrain/cmd/server
package servercmd

import (
	"context"
	agenthomecommand "telebrain/application/agenthome/command"
	agenthomequery "telebrain/application/agenthome/query"
	mcpclientquery "telebrain/application/mcpclient/query"
	agenthomectrl "telebrain/controllers/agenthome"
	mcpclientctrl "telebrain/controllers/mcpclient"
	selfupdatectrl "telebrain/controllers/selfupdate"
	agenthomedomain "telebrain/domain/agenthome"
	agenthomeservice "telebrain/services/agenthome"
	"telebrain/services/desktop/selfupdate"

	attachmentcommand "telebrain/application/attachment/command"
	attachmentquery "telebrain/application/attachment/query"
	auditcommand "telebrain/application/audit/command"
	brainquery "telebrain/application/brain/query"
	calendarquery "telebrain/application/calendar/query"
	commonquery "telebrain/application/common/query"
	followupcommand "telebrain/application/followup/command"
	followupquery "telebrain/application/followup/query"
	inboxcommand "telebrain/application/inbox/command"
	inboxquery "telebrain/application/inbox/query"
	memorycommand "telebrain/application/memory/command"
	memoryquery "telebrain/application/memory/query"
	modelcatalogapp "telebrain/application/modelcatalog"
	onboardingcommand "telebrain/application/onboarding/command"
	onboardingquery "telebrain/application/onboarding/query"
	projectcommand "telebrain/application/project/command"
	projectquery "telebrain/application/project/query"
	scheduling "telebrain/application/schedule"
	schedulecommand "telebrain/application/schedule/command"
	schedulequery "telebrain/application/schedule/query"
	appscheduledraft "telebrain/application/scheduledraft"
	sessioncommand "telebrain/application/session/command"
	sessionquery "telebrain/application/session/query"
	"telebrain/application/settings/command"
	"telebrain/application/settings/query"
	studiocommand "telebrain/application/studio/command"
	studioquery "telebrain/application/studio/query"
	todocommand "telebrain/application/todo/command"
	todoquery "telebrain/application/todo/query"
	todosynccommand "telebrain/application/todosync/command"
	todosyncquery "telebrain/application/todosync/query"
	todotypecommand "telebrain/application/todotype/command"
	todotypequery "telebrain/application/todotype/query"
	usagequery "telebrain/application/usage/query"
	userclientcommand "telebrain/application/userclient/command"
	userclientquery "telebrain/application/userclient/query"
	brainctrl "telebrain/controllers/brain"
	calendarctrl "telebrain/controllers/calendar"
	followupctrl "telebrain/controllers/followup"
	hometopicsctrl "telebrain/controllers/hometopics"
	mcpctrl "telebrain/controllers/mcp"
	memoryctrl "telebrain/controllers/memory"
	modelsctrl "telebrain/controllers/models"
	onboardingctrl "telebrain/controllers/onboarding"
	portcheckctrl "telebrain/controllers/portcheck"
	projectctrl "telebrain/controllers/project"
	schedulectrl "telebrain/controllers/schedule"
	scheduledraftctrl "telebrain/controllers/scheduledraft"
	sessionctrl "telebrain/controllers/session"
	settingsctrl "telebrain/controllers/settings"
	setupctrl "telebrain/controllers/setup"
	studioctrl "telebrain/controllers/studio"
	todoctrl "telebrain/controllers/todo"
	todosyncctrl "telebrain/controllers/todosync"
	todotypectrl "telebrain/controllers/todotype"
	usagectrl "telebrain/controllers/usage"
	userclientctrl "telebrain/controllers/userclient"
	"telebrain/database/repository"
	domainagent "telebrain/domain/agent"
	attachmentdomain "telebrain/domain/attachment"
	auditdomain "telebrain/domain/audit"
	"telebrain/domain/event"
	followupdomain "telebrain/domain/followup"
	heartbeatdomain "telebrain/domain/heartbeat"
	homemessagedomain "telebrain/domain/homemessage"
	hometopicdomain "telebrain/domain/hometopic"
	inboxdomain "telebrain/domain/inbox"
	"telebrain/domain/mcpclient"
	memorydomain "telebrain/domain/memory"
	modelcatalogdomain "telebrain/domain/modelcatalog"
	onboardingdomain "telebrain/domain/onboarding"
	projectdomain "telebrain/domain/project"
	"telebrain/domain/relay"
	reminderdomain "telebrain/domain/reminder"
	runtimedomain "telebrain/domain/runtime"
	scheduledomain "telebrain/domain/schedule"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
	studiodomain "telebrain/domain/studio"
	tododomain "telebrain/domain/todo"
	todosyncdomain "telebrain/domain/todosync"
	usagedomain "telebrain/domain/usage"
	userclientdomain "telebrain/domain/userclient"
	"telebrain/environment"
	"telebrain/routers"
	"telebrain/services/agent"
	"telebrain/services/brain"
	"telebrain/services/conversation"
	"telebrain/services/downloads"
	"telebrain/services/events"
	"telebrain/services/heartbeat"
	inboxservice "telebrain/services/inbox"
	"telebrain/services/mcp"
	onboardingservice "telebrain/services/onboarding"
	reminderservice "telebrain/services/reminder"
	"telebrain/services/scheduler"
	studioservice "telebrain/services/studio"
	"telebrain/services/supervisor"
	"telebrain/services/telegram"
	todosyncservice "telebrain/services/todosync"
	usageservice "telebrain/services/usage"
	userclientservice "telebrain/services/userclient"

	"github.com/google/wire"
)

var (
	// DatabaseSet provides the SQLite connection and the repositories on it.
	DatabaseSet = wire.NewSet(
		provideDatabase,
		repository.NewSettingsRepository,
		wire.Bind(new(settingsdomain.Repository), new(*repository.SettingsRepository)),
		wire.Bind(new(settingsdomain.UserClientStore), new(*repository.SettingsRepository)),
		repository.NewMCPClientRepository,
		wire.Bind(new(mcpclient.Repository), new(*repository.MCPClientRepository)),
		wire.Bind(new(mcp.ExternalClients), new(*repository.MCPClientRepository)),
		repository.NewTodoRepository,
		wire.Bind(new(tododomain.Repository), new(*repository.TodoRepository)),
		wire.Bind(new(inboxdomain.TodoFinder), new(*repository.TodoRepository)),
		repository.NewTodoTypeRepository,
		wire.Bind(new(tododomain.TypeRepository), new(*repository.TodoTypeRepository)),
		repository.NewConnectorRepository,
		wire.Bind(new(tododomain.ConnectorReader), new(*repository.ConnectorRepository)),
		repository.NewMemoryRepository,
		wire.Bind(new(inboxquery.SavedMemories), new(*repository.MemoryRepository)),
		wire.Bind(new(inboxquery.AllMemories), new(*repository.MemoryRepository)),
		wire.Bind(new(memorydomain.Repository), new(*repository.MemoryRepository)),
		repository.NewScheduleRepository,
		wire.Bind(new(scheduledomain.Repository), new(*repository.ScheduleRepository)),
		repository.NewInterestFeedFlagRepository,
		wire.Bind(new(scheduledomain.SeedFlag), new(*repository.InterestFeedFlagRepository)),
		repository.NewFollowupRepository,
		repository.NewHeartbeatNoticeRepository,
		wire.Bind(new(heartbeatdomain.NoticeStore), new(*repository.HeartbeatNoticeRepository)),
		repository.NewHeartbeatSource,
		wire.Bind(new(heartbeatdomain.Source), new(*repository.HeartbeatSource)),
		repository.NewReminderNoticeRepository,
		wire.Bind(new(reminderdomain.Store), new(*repository.ReminderNoticeRepository)),
		reminderservice.NewDelivery,
		repository.NewModelCatalogRepository,
		wire.Bind(new(modelcatalogdomain.Repository), new(*repository.ModelCatalogRepository)),
		wire.Bind(new(followupdomain.Repository), new(*repository.FollowupRepository)),
		repository.NewSyncRepository,
		wire.Bind(new(todosyncdomain.ConnectorStore), new(*repository.SyncRepository)),
		wire.Bind(new(todosyncdomain.SettingsStore), new(*repository.SyncRepository)),
		wire.Bind(new(todosyncdomain.LinkStore), new(*repository.SyncRepository)),
		wire.Bind(new(todosyncdomain.OptionStore), new(*repository.SyncRepository)),
		repository.NewDownloadRepository,
		wire.Bind(new(attachmentdomain.Repository), new(*repository.DownloadRepository)),
		repository.NewAuditRepository,
		wire.Bind(new(auditdomain.Repository), new(*repository.AuditRepository)),
		repository.NewProjectRepository,
		wire.Bind(new(projectdomain.Repository), new(*repository.ProjectRepository)),
		repository.NewSessionRepository,
		wire.Bind(new(session.Repository), new(*repository.SessionRepository)),
		repository.NewAIRunRepository,
		wire.Bind(new(usagedomain.Repository), new(*repository.AIRunRepository)),
		usageservice.NewWriter,
		wire.Bind(new(usagedomain.Recorder), new(*usageservice.Writer)),
		usageservice.NewPruner,
	)

	// StudioSet provides the studio manager, its notices and the setup the conversation service starts.
	StudioSet = wire.NewSet(
		repository.NewStudioRepository,
		providePublishingStudioRepository,
		wire.Bind(new(studiodomain.Repository), new(*studioservice.PublishingRepository)),
		provideStudioDependencies,
		studioservice.NewNotices,
		studioservice.NewService,
		wire.Bind(new(studiocommand.Operator), new(*studioservice.Service)),
		repository.NewDecisionNoticeRepository,
		provideStudioSetup,
		repository.NewHomeMessageRepository,
		wire.Bind(new(homemessagedomain.Repository), new(*repository.HomeMessageRepository)),
		wire.Bind(new(mcp.StudioCoordinator), new(*studioservice.Service)),
	)

	// MemorySet provides the long-term memory use cases and their controller.
	MemorySet = wire.NewSet(
		memorycommand.NewAddMemory,
		memorycommand.NewUpdateMemory,
		memorycommand.NewRemoveMemory,
		memoryquery.NewListVisibleMemories,
		memoryquery.NewListActiveMemories,
		wire.Bind(new(brain.MemoryReader), new(*memoryquery.ListActiveMemories)),
		memoryquery.NewListAllMemories,
		memoryquery.NewListMemoryTags,
		commonquery.NewGetChatLabels,
		wire.Bind(new(memoryctrl.LabelProvider), new(*commonquery.GetChatLabels)),
		repository.NewInboxHabitRepository,
		repository.NewCoworkerQuestionRepository,
		wire.Bind(new(memoryctrl.HabitChats), new(*repository.InboxHabitRepository)),
		memoryctrl.NewController,
		provideMemoryCommands,
	)

	// ProjectSet provides the project use cases and their controller.
	ProjectSet = wire.NewSet(
		projectcommand.NewCreateProject,
		projectcommand.NewUpdateProject,
		projectcommand.NewDeleteProject,
		projectcommand.NewSetProjectWritable,
		projectcommand.NewRemoveProject,
		projectquery.NewListProjects,
		wire.Bind(new(onboardingquery.ProjectLister), new(*projectquery.ListProjects)),
		repository.NewProjectProposalRepository,
		wire.Bind(new(projectdomain.ProposalRepository), new(*repository.ProjectProposalRepository)),
		projectcommand.NewProposeProject,
		wire.Bind(new(mcp.ProjectLister), new(*projectquery.ListProjects)),
		wire.Bind(new(mcp.ProjectProposer), new(*projectcommand.ProposeProject)),
		projectctrl.NewController,
		provideProjectCommands,
	)

	// ScheduleSet provides the schedule use cases, their controller, the brain's schedule tools and the scheduler.
	ScheduleSet = wire.NewSet(
		scheduling.NewSettingsReader,
		scheduling.NewHomeThreads,
		wire.Bind(new(scheduledomain.ThreadResolver), new(*scheduling.HomeThreads)),
		wire.Bind(new(scheduling.SettingsSource), new(*scheduling.SettingsReader)),
		schedulecommand.NewCreateSchedule,
		schedulecommand.NewSeedInterestFeed,
		schedulecommand.NewEditSchedule,
		schedulecommand.NewReplaceSchedule,
		schedulecommand.NewCancelSchedule,
		schedulecommand.NewDeleteSchedule,
		schedulecommand.NewPauseSchedule,
		schedulecommand.NewResumeSchedule,
		schedulecommand.NewClaimSchedule,
		schedulecommand.NewRecordScheduleRun,
		schedulequery.NewListSchedules,
		schedulequery.NewListForTool,
		schedulequery.NewGetSchedule,
		schedulequery.NewPreviewRule,
		schedulequery.NewListDue,
		schedulectrl.NewController,
		mcp.NewSessionThreads,
		wire.Bind(new(mcp.ThreadResolver), new(*mcp.SessionThreads)),
		scheduler.NewExecutor,
		wire.Bind(new(mcp.ScheduleExecutor), new(*scheduler.Executor)),
		provideSchedulerDependencies,
		scheduler.NewActivity,
		scheduler.NewService,
		wire.Bind(new(conversation.SchedulerStarter), new(*scheduler.Service)),
	)

	// TodoSyncSet provides the todo connectors, the sync settings and status, and the sync service.
	TodoSyncSet = wire.NewSet(
		todosynccommand.NewCreateConnector,
		todosynccommand.NewUpdateConnector,
		todosynccommand.NewDeleteConnector,
		todosynccommand.NewSaveSettings,
		todosynccommand.NewRefreshParamOptions,
		todosyncquery.NewListConnectors,
		todosyncquery.NewProbeTools,
		todosyncquery.NewPreviewOptions,
		wire.Bind(new(todosyncquery.ToolServer), new(*todosyncquery.ProbeTools)),
		provideConnectorSuggester,
		todosyncquery.NewSuggestConnector,
		todosyncquery.NewListConnectorTools,
		todosyncquery.NewPreviewConnector,
		todosyncquery.NewTestPush,
		todosyncquery.NewGetSettings,
		todosyncquery.NewGetStatus,
		todosyncquery.NewFeatureSwitch,
		wire.Bind(new(todosyncdomain.FeatureSwitch), new(*todosyncquery.FeatureSwitch)),
		todosyncservice.NewRunner,
		wire.Bind(new(todosyncdomain.Trigger), new(*todosyncservice.Runner)),
		wire.Bind(new(todosyncquery.RunState), new(*todosyncservice.Runner)),
		provideRemote,
		wire.Bind(new(todosyncdomain.Remote), new(*todosyncservice.Remote)),
		provideOptionsFetcher,
		wire.Bind(new(todosyncdomain.OptionsRefresher), new(*todosyncservice.OptionsFetcher)),
		provideTodoSyncDependencies,
		todosyncservice.NewService,
		wire.Bind(new(supervisor.SyncStarter), new(*todosyncservice.Service)),
		todosyncctrl.NewController,
	)

	// AttachmentSet provides the cleanup of the documents users uploaded and the records the conversation keeps of them.
	AttachmentSet = wire.NewSet(
		attachmentquery.NewGetRetention,
		wire.Bind(new(downloads.RetentionSource), new(*attachmentquery.GetRetention)),
		attachmentcommand.NewCleanupDownloads,
		wire.Bind(new(downloads.Cleaner), new(*attachmentcommand.CleanupDownloads)),
		downloads.NewService,
		wire.Bind(new(conversation.SweepStarter), new(*downloads.Service)),
		provideDownloads,
	)

	// FollowupSet provides the followup use cases, the brain's followup tools and the console list.
	FollowupSet = wire.NewSet(
		followupcommand.NewCreateFollowup,
		followupcommand.NewCancelFollowup,
		followupcommand.NewCompleteFollowup,
		followupcommand.NewClaimFollowup,
		followupcommand.NewAbandonFollowup,
		followupcommand.NewMarkFollowupNotified,
		followupquery.NewListFollowups,
		followupquery.NewGetFollowup,
		followupquery.NewListDueFollowups,
		followupquery.NewListPendingNotices,
		mcp.NewFollowupTools,
		followupctrl.NewController,
	)

	// ConversationSet provides the brain conversation: agent sessions, the reply relay and the chat service.
	ConversationSet = wire.NewSet(
		sessionquery.NewGetSession,
		sessionquery.NewListSessions,
		sessioncommand.NewUpsertSession,
		sessioncommand.NewSetSessionSummary,
		sessioncommand.NewDeleteSession,
		auditcommand.NewAddAuditLog,
		auditcommand.NewTrimAuditLog,
		wire.Bind(new(brain.AuditWriter), new(*auditcommand.AddAuditLog)),
		wire.Bind(new(brain.SessionDeleter), new(*sessioncommand.DeleteSession)),
		sessionctrl.NewController,
		wire.Bind(new(brain.SessionReader), new(*sessionquery.GetSession)),
		wire.Bind(new(brainquery.SessionReader), new(*sessionquery.GetSession)),
		wire.Bind(new(brain.SessionWriter), new(*sessioncommand.UpsertSession)),
		wire.Bind(new(brain.SummaryWriter), new(*sessioncommand.SetSessionSummary)),
		agent.NewResolver,
		wire.Bind(new(domainagent.Resolver), new(*agent.Resolver)),
		wire.Bind(new(studioservice.Providers), new(*agent.Resolver)),
		relay.New,
		wire.Bind(new(mcp.ReplyQueue), new(*relay.Relay)),
		wire.Bind(new(mcp.FileQueue), new(*relay.Relay)),
		wire.Bind(new(followupcommand.ReplyQueue), new(*relay.Relay)),
		provideBrainWorkdir,
		conversation.NewFollowupNotifier,
		wire.Bind(new(followupdomain.Notifier), new(*conversation.FollowupNotifier)),
		provideFollowupSetup,
		conversation.NewMemoryNotifier,
		wire.Bind(new(mcp.MemoryNotifier), new(*conversation.MemoryNotifier)),
		wire.Bind(new(inboxcommand.MemoryNotice), new(*conversation.MemoryNotifier)),
		conversation.NewService,
		provideTurnLog,
		wire.Bind(new(onboardingquery.TurnSource), new(*onboardingservice.TurnLog)),
		provideTopicRecord,
		repository.NewHomeTopicRepository,
		wire.Bind(new(hometopicdomain.Repository), new(*repository.HomeTopicRepository)),
		query.NewListHomeTopics,
		hometopicsctrl.NewController,
		provideAgentHomes,
		wire.Struct(new(agenthomeservice.Files)),
		wire.Bind(new(agenthomedomain.Files), new(agenthomeservice.Files)),
		wire.Bind(new(studioservice.Files), new(agenthomeservice.Files)),
		agenthomequery.NewAgents,
		agenthomecommand.NewSaveMemory,
		agenthomecommand.NewManageSkills,
		agenthomectrl.NewController,
		provideConversation,
		provideCoworkerSetup,
		heartbeat.NewHandle,
		provideHeartbeatSetup,
	)

	// EventSet provides the change-event hub every command publishes to.
	EventSet = wire.NewSet(
		provideEventHub,
		provideEventWatcher,
		wire.Bind(new(event.Publisher), new(*events.Hub)),
		provideEventsController,
	)

	// TodoSet provides the todo and todo type use cases and their controllers.
	TodoSet = wire.NewSet(
		provideClock,
		todocommand.NewCreateTodo,
		todocommand.NewUpdateTodo,
		todocommand.NewSetTodoStatus,
		todoquery.NewListActiveTodos,
		todoquery.NewListCompletedTodos,
		todoquery.NewListTodosByStatus,
		todoquery.NewGetTodo,
		todotypecommand.NewCreateTodoType,
		todotypecommand.NewUpdateTodoType,
		todotypecommand.NewDeleteTodoType,
		todotypequery.NewListTodoTypes,
		todotypequery.NewGetTypeCatalog,
		todoctrl.NewController,
		todotypectrl.NewController,
	)

	// MCPSet provides the MCP todo tools and the guarded endpoint.
	MCPSet = wire.NewSet(
		mcp.NewTodoTools,
		provideMessageTools,
		mcp.NewMemoryTools,
		mcp.NewScheduleTools,
		mcp.NewRunRegistry,
		wire.Bind(new(mcpctrl.RunTokens), new(*mcp.RunRegistry)),
		wire.Bind(new(scheduler.RunTokens), new(*mcp.RunRegistry)),
		wire.Bind(new(studioservice.RunTokens), new(*mcp.RunRegistry)),
		provideGeneralTools,
		mcp.NewHandler,
		mcpctrl.NewController,
		provideExternalGateway,
	)

	// SettingsSet provides the settings use cases and their controller.
	SettingsSet = wire.NewSet(
		query.NewGetConfig,
		provideSaveConfig,
		command.NewApplyConfig, command.NewStartSetup,
		settingsctrl.NewController,
	)

	// UserClientSet provides the Telegram user account: the login, the status, the dialogs and the receive task.
	UserClientSet = wire.NewSet(
		userclientdomain.NewPending,
		userclientdomain.NewHub,
		provideLoginFactory,
		provideUserClientSession,
		provideUserClientSource,
		userclientcommand.NewStartLogin,
		userclientcommand.NewSubmitCode,
		userclientcommand.NewSubmitPassword,
		userclientcommand.NewDisableUserClient,
		userclientquery.NewGetStatus,
		wire.Bind(new(onboardingquery.UserClientStatus), new(*userclientquery.GetStatus)),
		userclientquery.NewListDialogs,
		userclientquery.NewSearchDialogs,
		provideUserClientService,
		wire.Bind(new(supervisor.UserClientStarter), new(*userclientservice.Service)),
		userclientctrl.NewController,
	)

	// InboxSet provides the inbox: the candidates, the digest and its background task, the todo destination, the console
	// listing and the confirmation buttons.
	InboxSet = wire.NewSet(
		provideInboxRoot,
		inboxservice.NewStore,
		provideInboxCapture,
		repository.NewInboxCandidateRepository,
		repository.NewInboxAdviceRepository,
		repository.NewInboxAdviceOutboundRepository,
		wire.Bind(new(inboxdomain.OutboundRepository), new(*repository.InboxAdviceOutboundRepository)),
		provideOwnerSender,
		provideSendToken,
		inboxcommand.NewSendAdviceOutbound,
		provideAwaitingAdvice,
		wire.Bind(new(inboxdomain.AdviceRepository), new(*inboxservice.AwaitingAdvice)),
		wire.Bind(new(inboxservice.SurfacedSources), new(*repository.InboxAdviceRepository)),
		wire.Bind(new(inboxdomain.CandidateRepository), new(*repository.InboxCandidateRepository)),
		wire.Bind(new(inboxdomain.DigestStateRepository), new(*repository.InboxCandidateRepository)),
		wire.Bind(new(inboxdomain.ProcessedRepository), new(*repository.InboxCandidateRepository)),
		wire.Bind(new(inboxdomain.RecordFinder), new(*inboxservice.Store)),
		inboxservice.NewMytodoSink,
		wire.Bind(new(inboxdomain.TodoSink), new(*inboxservice.MytodoSink)),
		inboxcommand.NewAddCandidate,
		inboxcommand.NewDismissCandidate,
		inboxcommand.NewRestoreCandidate,
		inboxcommand.NewAcceptAdvice,
		inboxcommand.NewDismissAdvice,
		inboxcommand.NewRestoreAdvice,
		inboxcommand.NewProposeAdvice,
		inboxcommand.NewAdoptAdviceDraft,
		inboxcommand.NewSaveAdviceMemo,
		inboxcommand.NewSetAdviceKind,
		inboxcommand.NewSaveAdviceTracking,
		wire.Bind(new(inboxdomain.MemoStore), new(*repository.InboxAdviceRepository)),
		wire.Bind(new(inboxcommand.AdviceNotices), new(*inboxservice.AdviceRunner)),
		wire.Bind(new(inboxcommand.AdviceKeyboards), new(*inboxservice.AdviceRunner)),
		inboxcommand.NewDiscardAdviceProposal,
		provideAdviceThread,
		inboxcommand.NewSendAdviceMessage,
		inboxcommand.NewResetAdviceSession,
		wire.Bind(new(inboxdomain.AdviceSessionEraser), new(*repository.InboxAdviceRepository)),
		provideDiscussion,
		wire.Bind(new(inboxdomain.DiscussionPort), new(*conversation.Discussion)),
		inboxquery.NewAdvicePhotos,
		inboxquery.NewReadAdvice,
		wire.Bind(new(inboxdomain.TodoAdvice), new(*repository.InboxAdviceRepository)),
		wire.Bind(new(mcp.LinkedAdvice), new(*inboxquery.ReadAdvice)),
		provideListInbox,
		inboxquery.NewRelatedAdvice,
		wire.Bind(new(inboxdomain.AdviceSync), new(*repository.InboxAdviceRepository)),
		inboxquery.NewTodoAdviceSync,
		inboxcommand.NewResumeAdviceSync,
		provideInboxGate,
		provideInboxClassifier,
		wire.Bind(new(inboxservice.Classifier), new(*inboxservice.AgentClassifier)),
		provideInboxTitles,
		provideAdviceAnalyzer,
		wire.Bind(new(inboxservice.AdviceAnalyzer), new(*inboxservice.AgentAdviceAnalyzer)),
		provideAdviceRunner,
		provideAutoAsker,
		provideHabitRunner,
		provideOwnerHabits,
		provideAdvicePhotos,
		wire.Bind(new(inboxdomain.PhotoReader), new(*inboxservice.PhotoStore)),
		provideTestTicks,
		provideDigest,
		wire.Bind(new(mcp.DigestRunner), new(*inboxservice.Digest)),
		inboxservice.NewSummaries,
		wire.Bind(new(mcp.SummaryReader), new(*inboxservice.Summaries)),
		provideInboxTools,
		provideInboxService,
		wire.Bind(new(supervisor.InboxStarter), new(*inboxservice.Service)),
		provideInboxButtons,
		wire.Bind(new(conversation.ButtonHandler), new(*inboxservice.Buttons)),
		provideInboxController,
	)

	// RuntimeSet provides the process state, the apply gate and the supervisor.
	RuntimeSet = wire.NewSet(
		supervisor.NewState,
		wire.Bind(new(command.Runtime), new(*supervisor.State)),
		wire.Bind(new(runtimedomain.StatusProvider), new(*supervisor.State)),
		wire.Bind(new(mcpctrl.TokenProvider), new(*supervisor.State)),
		wire.Bind(new(portcheckctrl.Ports), new(*supervisor.State)),
		supervisor.NewApplyGate,
		wire.Bind(new(command.Applier), new(*supervisor.ApplyGate)),
		wire.Bind(new(command.SetupApplier), new(*supervisor.ApplyGate)),
		provideOutput,
		provideSupervisorDependencies,
		provideSupervisor,
	)

	// ConsoleSet provides the calendar, changelog, model catalog, brain information and port check of the console.
	ConsoleSet = wire.NewSet(
		provideScheduleDrafter,
		appscheduledraft.NewDraftSchedule,
		scheduledraftctrl.NewController,
		calendarquery.NewGetCalendar,
		calendarctrl.NewController,
		provideHeartbeatController,
		provideChangelogController,
		provideModelLister,
		wire.Bind(new(modelcatalogdomain.CLIReader), new(*agent.ModelLister)),
		modelcatalogapp.NewListModels,
		modelcatalogapp.NewToggleModel,
		modelsctrl.NewController,
		brainquery.NewGetBrainInfo,
		brainctrl.NewController,
		portcheckctrl.NewController,
		provideBrainProber,
		wire.Bind(new(settingsdomain.BrainProbe), new(*agent.Prober)),
		wire.Bind(new(settingsdomain.ClaudeAccountReader), new(*agent.Prober)),
		query.NewListBrainProfiles,
		query.NewListClaudeAccounts,
		query.NewGetBrainHandshake,
		provideChatDetector,
		wire.Bind(new(settingsdomain.ChatDetector), new(*telegram.ChatDetector)),
		query.NewListSetupChats,
		query.NewGetAssistantName,
		command.NewUseFreePort,
		command.NewSaveInboxWatch,
		provideAutoStartReader,
		onboardingquery.NewGetChecklist,
		repository.NewDismissalRepository,
		wire.Bind(new(onboardingdomain.DismissalRepository), new(*repository.DismissalRepository)),
		onboardingquery.NewGetDismissal,
		onboardingcommand.NewDismissChecklist,
		onboardingctrl.NewController,
		setupctrl.NewController,
		mcpclientquery.NewListClients,
		provideManageMCPClients,
		mcpclientctrl.NewController,
		studioquery.NewListStudios,
		studioquery.NewGetStudio,
		studioquery.NewListMessages,
		studioquery.NewListTasks,
		studioquery.NewGetTask,
		studioquery.NewTaskLog,
		studioquery.NewDecisions,
		studiocommand.NewManageStudios,
		studioctrl.NewController,
		usagequery.NewGetUsage,
		usagectrl.NewController,
		provideConsoleExtras,
	)

	// UpdateSet provides the update of the tray build and its API.
	UpdateSet = wire.NewSet(
		repository.NewUpdatePreferencesRepository,
		wire.Bind(new(settingsdomain.UpdatePreferences), new(*repository.UpdatePreferencesRepository)),
		provideUpdates,
		wire.Bind(new(selfupdatectrl.Updates), new(*selfupdate.Manager)),
		selfupdatectrl.NewController,
	)

	// RouteSet provides the HTTP routes.
	RouteSet = wire.NewSet(
		provideStatusController,
		provideViews,
		provideMiniApp,
		provideLogs,
		routers.NewConsole,
	)
)

// InitializeApp assembles the server for the given startup options.
func InitializeApp(ctx context.Context, options environment.Options, telegramBaseURL TelegramBaseURL, inboxFeed InboxFeedURL, tickTriggers TestTickTriggers) (*App, func(), error) {
	wire.Build(DatabaseSet, EventSet, TodoSet, MemorySet, ProjectSet, ScheduleSet, FollowupSet, StudioSet, ConsoleSet, TodoSyncSet, AttachmentSet, ConversationSet, MCPSet, SettingsSet, UserClientSet, InboxSet, RuntimeSet, UpdateSet, RouteSet, NewApp)
	return nil, nil, nil
}
