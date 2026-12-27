// Package routers registers the HTTP routes.
package routers

import (
	agenthomectrl "telebrain/controllers/agenthome"
	brainctrl "telebrain/controllers/brain"
	calendarctrl "telebrain/controllers/calendar"
	changelogctrl "telebrain/controllers/changelog"
	eventsctrl "telebrain/controllers/events"
	followupctrl "telebrain/controllers/followup"
	"telebrain/controllers/handler"
	heartbeatctrl "telebrain/controllers/heartbeat"
	hometopicsctrl "telebrain/controllers/hometopics"
	inboxctrl "telebrain/controllers/inbox"
	logsctrl "telebrain/controllers/logs"
	mcpctrl "telebrain/controllers/mcp"
	mcpclientctrl "telebrain/controllers/mcpclient"
	memoryctrl "telebrain/controllers/memory"
	"telebrain/controllers/middleware"
	modelsctrl "telebrain/controllers/models"
	onboardingctrl "telebrain/controllers/onboarding"
	portcheckctrl "telebrain/controllers/portcheck"
	projectctrl "telebrain/controllers/project"
	schedulectrl "telebrain/controllers/schedule"
	scheduledraftctrl "telebrain/controllers/scheduledraft"
	selfupdatectrl "telebrain/controllers/selfupdate"
	sessionctrl "telebrain/controllers/session"
	settingsctrl "telebrain/controllers/settings"
	setupctrl "telebrain/controllers/setup"
	statusctrl "telebrain/controllers/status"
	studioctrl "telebrain/controllers/studio"
	testticksctrl "telebrain/controllers/testticks"
	todoctrl "telebrain/controllers/todo"
	todosyncctrl "telebrain/controllers/todosync"
	todotypectrl "telebrain/controllers/todotype"
	usagectrl "telebrain/controllers/usage"
	userclientctrl "telebrain/controllers/userclient"
	viewsctrl "telebrain/controllers/views"
	runtimedomain "telebrain/domain/runtime"
	todosyncdomain "telebrain/domain/todosync"

	"github.com/gofiber/fiber/v3"
)

const (
	requestUnparsableMessage         = "請求無法解析"
	todosUnavailableMessage          = "服務未就緒，無法管理待辦"
	typesUnavailableMessage          = "服務未就緒，無法管理待辦類型"
	syncUnavailableMessage           = "服務未就緒，無法管理外部同步"
	memoryUnavailableMessage         = "服務未就緒，無法管理記憶"
	projectUnavailableMessage        = "服務未就緒，無法管理專案"
	sessionUnavailableMessage        = "服務未就緒，無法瀏覽 session"
	scheduleUnavailableMessage       = "服務未就緒，無法瀏覽排程"
	followupsUnavailableMessage      = "服務未就緒，無法讀取進行中工作"
	studiosUnavailableMessage        = "服務未就緒，無法使用工作室"
	modelsUnavailableMessage         = "服務未就緒"
	scheduleUnparsableMessage        = "排程資料格式錯誤"
	schedulePreviewUnparsableMessage = "請提供 cron 與 is_recurring"
)

// Extras are the controllers of the console routes that need nothing of the others; a nil one is not served.
type Extras struct {
	// SyncSwitch decides whether the todo sync routes are served; nil refuses them.
	SyncSwitch todosyncdomain.FeatureSwitch
	// SendToken is the token of this launch that the console page must carry to send from the owner's account; empty
	// admits no send.
	SendToken     string
	Followups     *followupctrl.Controller
	Calendar      *calendarctrl.Controller
	Heartbeat     *heartbeatctrl.Controller
	Changelog     *changelogctrl.Controller
	Models        *modelsctrl.Controller
	Brain         *brainctrl.Controller
	PortCheck     *portcheckctrl.Controller
	ScheduleDraft *scheduledraftctrl.Controller
	Setup         *setupctrl.Controller
	Onboarding    *onboardingctrl.Controller
	HomeTopics    *hometopicsctrl.Controller
	Agents        *agenthomectrl.Controller
	Updates       *selfupdatectrl.Controller
	MCPClients    *mcpclientctrl.Controller
	Usage         *usagectrl.Controller
	Studios       *studioctrl.Controller
}

// Console registers the console, settings and MCP routes.
type Console struct {
	settings   *settingsctrl.Controller
	status     *statusctrl.Controller
	events     *eventsctrl.Controller
	todos      *todoctrl.Controller
	todoTypes  *todotypectrl.Controller
	todoSync   *todosyncctrl.Controller
	memories   *memoryctrl.Controller
	projects   *projectctrl.Controller
	schedules  *schedulectrl.Controller
	sessions   *sessionctrl.Controller
	mcp        *mcpctrl.Controller
	views      *viewsctrl.Controller
	logs       *logsctrl.Controller
	userClient *userclientctrl.Controller
	inbox      *inboxctrl.Controller
	ticks      *testticksctrl.Controller
	extras     Extras
	runtime    runtimedomain.StatusProvider
}

// NewConsole creates the route set.
func NewConsole(
	settings *settingsctrl.Controller,
	status *statusctrl.Controller,
	events *eventsctrl.Controller,
	todos *todoctrl.Controller,
	todoTypes *todotypectrl.Controller,
	todoSync *todosyncctrl.Controller,
	memories *memoryctrl.Controller,
	projects *projectctrl.Controller,
	schedules *schedulectrl.Controller,
	sessions *sessionctrl.Controller,
	mcp *mcpctrl.Controller,
	views *viewsctrl.Controller,
	logs *logsctrl.Controller,
	userClient *userclientctrl.Controller,
	inbox *inboxctrl.Controller,
	ticks *testticksctrl.Controller,
	extras Extras,
	runtime runtimedomain.StatusProvider,
) *Console {
	return &Console{settings: settings, status: status, events: events, todos: todos, todoTypes: todoTypes, todoSync: todoSync, memories: memories, projects: projects, schedules: schedules, sessions: sessions, mcp: mcp, views: views, logs: logs, userClient: userClient, inbox: inbox, ticks: ticks, extras: extras, runtime: runtime}
}

// registerStudioDecisionRoutes installs the routes of the studio decisions that wait for the owner under router; the Mini
// App serves the same set, and no other studio route, under its own prefix.
func (console *Console) registerStudioDecisionRoutes(router fiber.Router) {
	decisions := router.Group("/studio-decisions", middleware.RequireRunning(console.runtime, studiosUnavailableMessage))
	decisions.Get("", handler.ResponseHandler(console.extras.Studios.Decisions))
	decisions.Get("/:id", handler.ResponseHandler(console.extras.Studios.Decision))
	decisions.Post("/:id/answer", handler.BodyHandler(console.extras.Studios.AnswerDecision, handler.WithUnmarshalMessage(requestUnparsableMessage)))
}

// registerInboxRoutes installs the inbox routes under router; the Mini App serves the same set under its own prefix.
// sendGuards run before the route that sends from the owner's account: the console passes its token guard, the Mini App
// has its own pass check.
func (console *Console) registerInboxRoutes(router fiber.Router, sendGuards ...fiber.Handler) {
	send := make([]any, 0, len(sendGuards)+1)
	for _, guard := range sendGuards {
		send = append(send, guard)
	}
	send = append(send, handler.EmptyHandler(console.inbox.SendAsOwner))
	router.Post("/inbox/advice/:id/send", send[0], send[1:]...)
	router.Get("/inbox", handler.ResponseHandler(console.inbox.List))
	router.Post("/inbox/candidates/:id/accept", handler.EmptyHandler(console.inbox.Accept))
	router.Post("/inbox/candidates/:id/dismiss", handler.EmptyHandler(console.inbox.Dismiss))
	router.Post("/inbox/candidates/:id/restore", handler.EmptyHandler(console.inbox.Restore))
	router.Post("/inbox/advice/:id/accept", handler.EmptyHandler(console.inbox.AcceptAdvice))
	router.Post("/inbox/advice/:id/dismiss", handler.EmptyHandler(console.inbox.DismissAdvice))
	router.Post("/inbox/advice/:id/restore", handler.EmptyHandler(console.inbox.RestoreAdvice))
	router.Get("/inbox/advice/:id/thread", handler.EmptyHandler(console.inbox.Thread))
	router.Get("/inbox/advice/:id", handler.EmptyHandler(console.inbox.Advice))
	router.Get("/inbox/advice/:id/images/:message_id", handler.EmptyHandler(console.inbox.Image))
	router.Post("/inbox/advice/:id/messages", handler.EmptyHandler(console.inbox.SendMessage))
	router.Post("/inbox/advice/:id/proposal/adopt", handler.EmptyHandler(console.inbox.AdoptProposal))
	router.Post("/inbox/advice/:id/proposal/discard", handler.EmptyHandler(console.inbox.DiscardProposal))
	router.Post("/inbox/advice/:id/session/reset", handler.EmptyHandler(console.inbox.ResetSession))
	router.Post("/inbox/advice/:id/memo", handler.EmptyHandler(console.inbox.SaveMemo))
	router.Post("/inbox/advice/:id/kind", handler.EmptyHandler(console.inbox.SetKind))
	router.Post("/inbox/advice/:id/tracking", handler.EmptyHandler(console.inbox.SaveTracking))
	router.Post("/inbox/advice/:id/nudge", handler.EmptyHandler(console.inbox.Nudge))
	router.Get("/inbox/advice/:id/related", handler.EmptyHandler(console.inbox.Related))
}

// sendToken is GET /api/inbox/send-token: the token the console page carries to send from the owner's account. The Mini
// App has no such route.
func (console *Console) sendToken(req *handler.EmptyRequest) error {
	return req.Ctx.JSON(fiber.Map{"ok": true, "token": console.extras.SendToken})
}

// registerTodoRoutes installs the todo routes under router; the Mini App serves the same set under its own prefix.
func (console *Console) registerTodoRoutes(router fiber.Router) {
	todos := router.Group("/todos", middleware.RequireRunning(console.runtime, todosUnavailableMessage))
	{
		todos.Get("", handler.ResponseHandler(console.todos.List))
		todos.Post("", handler.BodyHandler(console.todos.Create, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		todos.Get("/completed", handler.QueryHandler(console.todos.ListCompleted))
		todos.Get("/:id", handler.ResponseHandler(console.todos.Get))
		todos.Patch("/:id", handler.BodyHandler(console.todos.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))
	}
}

// Register installs every route on app; the same-origin guard covers the pages, /static, /api and /settings/api,
// and /mcp carries its own token check.
func (console *Console) Register(app *fiber.App) {
	if console.ticks != nil && console.ticks.Enabled {
		app.Post(testticksctrl.AdvicePath, middleware.SameOrigin, handler.ResponseHandler(console.ticks.Advice))
		app.Post(testticksctrl.HeartbeatPath, middleware.SameOrigin, handler.ResponseHandler(console.ticks.Heartbeat))
	}

	app.Get("/", middleware.SameOrigin, console.views.Page)
	app.Get("/settings", middleware.SameOrigin, console.views.Page)
	app.Get("/static/*", middleware.SameOrigin, console.views.Asset)

	api := app.Group("/api", middleware.SameOrigin)
	{
		api.Get("/status", handler.ResponseHandler(console.status.Get))
		api.Get("/events", console.events.Get)
		api.Get("/logs", handler.ResponseHandler(console.logs.Get))

		console.registerInboxRoutes(api, middleware.RequireSendToken(console.extras.SendToken))
		api.Get("/inbox/send-token", handler.EmptyHandler(console.sendToken))
		console.registerTodoRoutes(api)
		console.registerStudioDecisionRoutes(api)
		// console only: the Mini App has no control for it
		api.Post("/todos/:id/advice-sync/resume", middleware.RequireRunning(console.runtime, todosUnavailableMessage), handler.EmptyHandler(console.todos.ResumeAdviceSync))

		todoTypes := api.Group("/todo-types", middleware.RequireRunning(console.runtime, typesUnavailableMessage))
		{
			todoTypes.Get("", handler.ResponseHandler(console.todoTypes.List))
			todoTypes.Post("", handler.BodyHandler(console.todoTypes.Create, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			todoTypes.Patch("/:id", handler.BodyHandler(console.todoTypes.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			todoTypes.Delete("/:id", handler.ResponseHandler(console.todoTypes.Delete))
		}

		syncEnabled := middleware.RequireTodoSync(console.extras.SyncSwitch, syncUnavailableMessage)
		connectors := api.Group("/todo-connectors", middleware.RequireRunning(console.runtime, syncUnavailableMessage), syncEnabled)
		{
			connectors.Get("", handler.EmptyHandler(console.todoSync.List))
			connectors.Post("", handler.BodyHandler(console.todoSync.Create, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			connectors.Post("/tools", handler.BodyHandler(console.todoSync.ProbeTools, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			connectors.Post("/options-preview", handler.BodyHandler(console.todoSync.OptionsPreview, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			connectors.Post("/suggest", handler.BodyHandler(console.todoSync.Suggest, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			connectors.Patch("/:id", handler.BodyHandler(console.todoSync.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			connectors.Delete("/:id", handler.EmptyHandler(console.todoSync.Delete))
			connectors.Post("/:id/tools", handler.EmptyHandler(console.todoSync.Tools))
			connectors.Post("/:id/preview", handler.EmptyHandler(console.todoSync.Preview))
			connectors.Post("/:id/test-push", handler.EmptyHandler(console.todoSync.TestPush))
			connectors.Post("/:id/params/:name/refresh-options", handler.EmptyHandler(console.todoSync.RefreshOptions))
		}

		todoSync := api.Group("/todo-sync", middleware.RequireRunning(console.runtime, syncUnavailableMessage), syncEnabled)
		{
			todoSync.Get("/settings", handler.EmptyHandler(console.todoSync.GetSettings))
			todoSync.Patch("/settings", handler.BodyHandler(console.todoSync.PatchSettings, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			todoSync.Get("/status", handler.EmptyHandler(console.todoSync.Status))
			todoSync.Post("/run", handler.EmptyHandler(console.todoSync.Run))
		}

		memories := api.Group("/memories", middleware.RequireRunning(console.runtime, memoryUnavailableMessage))
		{
			memories.Get("", handler.ResponseHandler(console.memories.List))
			memories.Get("/tags", handler.ResponseHandler(console.memories.Tags))
			memories.Post("", handler.BodyHandler(console.memories.Create, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			memories.Put("/:id", handler.BodyHandler(console.memories.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			memories.Delete("/:id", handler.ResponseHandler(console.memories.Delete))
		}

		projects := api.Group("/projects", middleware.RequireRunning(console.runtime, projectUnavailableMessage))
		{
			projects.Get("", handler.ResponseHandler(console.projects.List))
			projects.Post("", handler.BodyHandler(console.projects.Create, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			projects.Put("/:id", handler.BodyHandler(console.projects.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			projects.Delete("/:id", handler.ResponseHandler(console.projects.Delete))
		}

		followups := api.Group("/followups", middleware.RequireRunning(console.runtime, followupsUnavailableMessage))
		{
			followups.Get("", handler.QueryHandler(console.extras.Followups.List))
		}

		calendar := api.Group("/calendar", middleware.RequireRunning(console.runtime, todosUnavailableMessage))
		{
			calendar.Get("", handler.QueryHandler(console.extras.Calendar.Get))
		}

		heartbeat := api.Group("/heartbeat")
		{
			heartbeat.Get("/today", handler.ResponseHandler(console.extras.Heartbeat.Today))
			heartbeat.Get("/checklist", handler.ResponseHandler(console.extras.Heartbeat.GetChecklist))
			heartbeat.Put("/checklist", handler.BodyHandler(console.extras.Heartbeat.PutChecklist, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		}

		api.Get("/usage", handler.QueryHandler(console.extras.Usage.Get))

		studios := api.Group("/studios", middleware.RequireRunning(console.runtime, studiosUnavailableMessage))
		{
			studios.Get("", handler.ResponseHandler(console.extras.Studios.List))
			studios.Post("", handler.BodyHandler(console.extras.Studios.Create, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			studios.Get("/:id", handler.ResponseHandler(console.extras.Studios.Get))
			studios.Patch("/:id", handler.BodyHandler(console.extras.Studios.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			studios.Get("/:id/messages", handler.ResponseHandler(console.extras.Studios.Messages))
			studios.Post("/:id/messages", handler.BodyHandler(console.extras.Studios.Say, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			studios.Post("/:id/restart-pm", handler.ResponseHandler(console.extras.Studios.RestartPM))
			studios.Post("/:id/pause", handler.ResponseHandler(console.extras.Studios.Pause))
			studios.Post("/:id/resume", handler.ResponseHandler(console.extras.Studios.Resume))
			studios.Get("/:id/tasks", handler.ResponseHandler(console.extras.Studios.Tasks))
			studios.Post("/:id/read", handler.ResponseHandler(console.extras.Studios.MarkAllRead))
		}
		studioTasks := api.Group("/studio-tasks", middleware.RequireRunning(console.runtime, studiosUnavailableMessage))
		{
			studioTasks.Get("/:id", handler.ResponseHandler(console.extras.Studios.Task))
			studioTasks.Patch("/:id", handler.BodyHandler(console.extras.Studios.Rename, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			studioTasks.Delete("/:id", handler.ResponseHandler(console.extras.Studios.Delete))
			studioTasks.Post("/:id/answer", handler.BodyHandler(console.extras.Studios.Answer, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			studioTasks.Post("/:id/messages", handler.BodyHandler(console.extras.Studios.Tell, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			studioTasks.Post("/:id/stop", handler.ResponseHandler(console.extras.Studios.Stop))
			studioTasks.Post("/:id/resume", handler.ResponseHandler(console.extras.Studios.ResumeTask))
			studioTasks.Post("/:id/read", handler.ResponseHandler(console.extras.Studios.MarkRead))
			studioTasks.Post("/:id/complete", handler.ResponseHandler(console.extras.Studios.Complete))
			studioTasks.Get("/:id/log", handler.ResponseHandler(console.extras.Studios.Log))
		}
		api.Get("/changelog", handler.ResponseHandler(console.extras.Changelog.Get))
		api.Get("/brain", handler.ResponseHandler(console.extras.Brain.Get))
		api.Get("/onboarding", handler.ResponseHandler(console.extras.Onboarding.Get))
		api.Post("/onboarding/dismiss", handler.ResponseHandler(console.extras.Onboarding.Dismiss))

		models := api.Group("/models", middleware.RequireRunning(console.runtime, modelsUnavailableMessage))
		{
			models.Get("", handler.QueryHandler(console.extras.Models.List))
			models.Put("/toggle", handler.BodyHandler(console.extras.Models.Toggle, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		}

		api.Post("/schedules/draft", middleware.RequireRunning(console.runtime, scheduleUnavailableMessage), handler.BodyHandler(console.extras.ScheduleDraft.Post, handler.WithUnmarshalMessage("請提供 sentence")))

		schedules := api.Group("/schedules", middleware.RequireRunning(console.runtime, scheduleUnavailableMessage))
		{
			schedules.Get("", handler.QueryHandler(console.schedules.List))
			schedules.Post("", handler.BodyHandler(console.schedules.Create, handler.WithUnmarshalMessage(scheduleUnparsableMessage)))
			schedules.Post("/preview", handler.BodyHandler(console.schedules.Preview, handler.WithUnmarshalMessage(schedulePreviewUnparsableMessage)))
			schedules.Get("/:id", handler.ResponseHandler(console.schedules.Get))
			schedules.Put("/:id", handler.BodyHandler(console.schedules.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			schedules.Delete("/:id", handler.ResponseHandler(console.schedules.Delete))
			schedules.Post("/:id/pause", handler.ResponseHandler(console.schedules.Pause))
			schedules.Post("/:id/resume", handler.ResponseHandler(console.schedules.Resume))
		}

		api.Get("/sessions", middleware.RequireRunning(console.runtime, sessionUnavailableMessage), handler.ResponseHandler(console.sessions.List))
	}

	settings := app.Group("/settings/api", middleware.SameOrigin)
	{
		settings.Get("/config", handler.ResponseHandler(console.settings.Get))
		settings.Put("/config", handler.BodyHandler(console.settings.Put, handler.WithUnmarshalMessage("設定內容無法解析")))
		settings.Post("/apply", handler.ResponseHandler(console.settings.Apply))
		settings.Post("/check-port", handler.BodyHandler(console.extras.PortCheck.Check, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		settings.Get("/chat/home-threads", handler.ResponseHandler(console.extras.HomeTopics.List))
		settings.Get("/agents", handler.ResponseHandler(console.extras.Agents.List))
		settings.Get("/agents/:id/memory", handler.ResponseHandler(console.extras.Agents.Memory))
		settings.Put("/agents/:id/memory", handler.BodyHandler(console.extras.Agents.SaveMemory, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		settings.Get("/agents/:id/skills", handler.ResponseHandler(console.extras.Agents.Skills))
		settings.Post("/agents/:id/skills", handler.BodyHandler(console.extras.Agents.CreateSkill, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		settings.Get("/agents/:id/skills/:root/:folder", handler.ResponseHandler(console.extras.Agents.Skill))
		settings.Put("/agents/:id/skills/:root/:folder", handler.BodyHandler(console.extras.Agents.SaveSkill, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		settings.Delete("/agents/:id/skills/:root/:folder", handler.ResponseHandler(console.extras.Agents.DeleteSkill))
		settings.Get("/setup/agents", handler.ResponseHandler(console.extras.Setup.List))
		settings.Get("/setup/claude-accounts", handler.ResponseHandler(console.extras.Setup.ClaudeAccounts))
		settings.Post("/setup/agents/check", handler.BodyHandler(console.extras.Setup.Check, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		settings.Post("/setup/start", handler.BodyHandler(console.settings.Start, handler.WithUnmarshalMessage("設定內容無法解析")))
		settings.Post("/setup/detect", handler.BodyHandler(console.extras.Setup.Detect, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		settings.Post("/setup/use-free-port", handler.EmptyHandler(console.extras.Setup.UseFreePort))
		settings.Put("/setup/inbox", handler.BodyHandler(console.extras.Setup.SaveInbox, handler.WithUnmarshalMessage(requestUnparsableMessage)))

		if clients := console.extras.MCPClients; clients != nil {
			settings.Get("/mcp-clients", handler.ResponseHandler(clients.List))
			settings.Post("/mcp-clients", handler.BodyHandler(clients.Create, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			settings.Patch("/mcp-clients/:id", handler.BodyHandler(clients.Update, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			settings.Post("/mcp-clients/:id/rotate", handler.ResponseHandler(clients.Rotate))
			settings.Delete("/mcp-clients/:id", handler.ResponseHandler(clients.Delete))
			settings.Post("/mcp-clients/lockdown/restore", handler.ResponseHandler(clients.RestoreLockdown))
			settings.Post("/mcp-clients/lockdown/dismiss", handler.ResponseHandler(clients.DismissLockdown))
		}

		if updates := console.extras.Updates; updates != nil {
			settings.Get("/update", handler.ResponseHandler(updates.Get))
			settings.Post("/update/check", handler.EmptyHandler(updates.Check))
			settings.Post("/update/download", handler.EmptyHandler(updates.Download))
			settings.Post("/update/restart", handler.EmptyHandler(updates.Restart))
			settings.Post("/update/skip", handler.BodyHandler(updates.Skip, handler.WithUnmarshalMessage(requestUnparsableMessage)))
			settings.Put("/update/auto-check", handler.BodyHandler(updates.AutoCheck, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		}

		settings.Get("/user-client/status", handler.ResponseHandler(console.userClient.Status))
		settings.Post("/user-client/start", handler.BodyHandler(console.userClient.Start, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		settings.Post("/user-client/code", handler.BodyHandler(console.userClient.Code, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		settings.Post("/user-client/password", handler.BodyHandler(console.userClient.Password, handler.WithUnmarshalMessage(requestUnparsableMessage)))
		settings.Get("/inbox/recent-dialogs", handler.ResponseHandler(console.userClient.RecentDialogs))
		settings.Get("/inbox/search-dialogs", handler.EmptyHandler(console.userClient.SearchDialogs))
	}

	app.All("/mcp", console.mcp.Serve)
}
