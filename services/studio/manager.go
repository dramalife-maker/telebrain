// Package studio runs the sessions of the studios: one PM per studio that the owner talks to, the tasks it opens, the
// worker of each task and the sub-workers a worker opens, the events they push, the reports the PM hands to the
// coordinator, and the limits and stops that Go keeps whatever the agents do.
package studio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/agenthome"
	"telebrain/domain/homemessage"
	"telebrain/domain/project"
	"telebrain/domain/studio"
	"telebrain/domain/untrusted"
	"telebrain/services/mcp"
	"telebrain/services/scheduler"
)

// ErrNotRunning is a request made while the manager is not started: before it starts, restart handling is not done.
var ErrNotRunning = studio.ErrNotRunning

// errStoppedWhileOpening is a session that was stopped while its agent was opening: it ended already and its agent is
// closed.
var errStoppedWhileOpening = errors.New("the session was stopped while it opened")

// errParentGone is a sub-worker whose parent worker ended before the sub-worker was registered.
var errParentGone = errors.New("the parent worker has ended")

// DefaultTick is how often a started manager checks the time limits, the PM renewals and the undelivered notices.
const DefaultTick = 30 * time.Second

// Notifier is told that events wait for the coordinator; *brain.Brain implements it.
type Notifier interface {
	// DeliverStudio gives the pending notices to the session of the main conversation when it can take them now.
	DeliverStudio(ctx context.Context)
}

// RunTokens issues the credentials of studio sessions; *mcp.RunRegistry implements it.
type RunTokens interface {
	BeginStudioPM(run mcp.StudioPMRun) (token string, end func())
	BeginStudioWorker(run mcp.StudioWorkerRun) (token string, end func())
	BeginStudioSubWorker(run mcp.StudioSubWorkerRun) (token string, end func())
}

// Files is the file system of the studio folders.
type Files interface {
	CreateStudioFolder(home string, studioID int64) (string, error)
	Skills(home string) ([]agenthome.Skill, error)
}

// ModelRules decides whether a session may be opened with a model and an effort; nil means the global setting.
type ModelRules interface {
	Check(ctx context.Context, model, effort *string) error
}

// Providers finds the AI Providers the studios run on; *agent.Resolver of the services implements it. Both methods fail
// with an error that wraps agent.ErrProviderUnusable for a provider that does not exist or is not of kind claude-code.
type Providers interface {
	// ResolveProvider builds the backend of the provider; its Model and Effort are nil.
	ResolveProvider(ctx context.Context, id int64) (agent.Resolved, error)
	// CheckProvider only checks that the provider can be resolved.
	CheckProvider(ctx context.Context, id int64) error
}

// Dependencies are what a Manager runs on.
type Dependencies struct {
	Repo      studio.Repository
	Providers Providers
	Runs      RunTokens
	Files     Files
	Models    ModelRules
	// Audit records the permission requests the gates refuse; nil records none.
	Audit scheduler.AuditWriter
	// HomeMessages are the owner's messages of the main conversation a handover copies; nil refuses every handover
	// and keeps none.
	HomeMessages homemessage.Repository
	// Now is time.Now in production.
	Now func() time.Time
}

// ProjectLister lists every project with its path and whether it is writable.
type ProjectLister interface {
	Handle(ctx context.Context) ([]project.Project, error)
}

// Options are what a started manager is configured with.
type Options struct {
	// DataDir is the folder that holds the database; the folders of the studios are in its studios folder.
	DataDir string
	// Rules are the rules of a session whose working folder is folder and whose studio may use the projects, as a
	// schedule has them.
	Rules func(folder string, projectIDs []int64) scheduler.RunRules
	// Projects lists the projects the sessions are told of; it must be the list Rules decide from. Nil lists none.
	Projects ProjectLister
	// MCPServer is the server the sessions call; each session connects with the token of its own run.
	MCPServer agent.MCPServer
	// Notifier tells the coordinator of the events that wait for it; nil tells nobody.
	Notifier Notifier
	// Notice shows the owner the decisions that wait; nil shows none.
	Notice *DecisionNotice
	// ClaimHandover counts one handover of the running turn of the main conversation that an owner message started,
	// citing the owner messages cited, or refuses it; nil refuses every handover.
	ClaimHandover func(cited []int64) error
	// ClaimStop counts one stop of a task by that turn and returns what gives it back when nothing was stopped, or
	// refuses it; nil refuses every stop.
	ClaimStop func(cited []int64) (giveBack func(), err error)
	Limits    studio.Limits
	// Tick is how often the time limits and renewals are checked and the notices offered again; 0 checks only when asked.
	Tick time.Duration
}

// sessionKind is what a live session does.
type sessionKind int

const (
	kindPM sessionKind = iota
	kindWorker
	kindSub
)

// live is a session that runs in this process.
type live struct {
	row    studio.Session
	kind   sessionKind
	studio agent.StudioRef
	agent  agent.Session
	ctx    context.Context
	cancel context.CancelFunc
	endRun func()
	logs   *logBuffer
	// opening is the opening prompt of a PM, sent with its first item.
	opening string
	// guarded by Manager.mutex; starting is set while the agent opens, when agent is nil and the queue is not run.
	starting    bool
	queue       []string
	pumping     bool
	ended       bool
	doneKnown   bool
	doneSummary string
}

func (session *live) taskID() int64 {
	if session.row.TaskID == nil {
		return 0
	}
	return *session.row.TaskID
}

// Manager runs the studio sessions of the running configuration.
type Manager struct {
	deps    Dependencies
	options Options

	mutex     sync.Mutex
	base      context.Context
	accepting bool
	sessions  map[int64]*live
	studios   map[int64]*studioRun
	group     sync.WaitGroup
	logWriter *logWriter
	// answering is held while a resumed task without a worker is answered.
	answering sync.Mutex
}

// NewManager creates a manager that is not started.
func NewManager(deps Dependencies, options Options) *Manager {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if options.Limits == (studio.Limits{}) {
		options.Limits = studio.DefaultLimits
	}
	manager := &Manager{deps: deps, options: options, sessions: map[int64]*live{}, studios: map[int64]*studioRun{}}
	manager.logWriter = newLogWriter(manager)
	return manager
}

func (manager *Manager) now() time.Time { return manager.deps.Now() }

// Start ends the sessions the last run left, offers the notices it left, starts the queued tasks, and only then accepts
// messages; with a Tick it also keeps the time limits, the renewals and the notices and prunes what is old. The
// returned function stops the sessions that run without recording an end for them: the next start marks them
// interrupted.
func (manager *Manager) Start(parent context.Context) (stop func()) {
	ctx, cancel := context.WithCancel(parent)
	manager.mutex.Lock()
	manager.base = ctx
	manager.mutex.Unlock()
	interrupted, err := manager.recover(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "studio sessions of the last run were not ended", "error", err)
	}
	studios, err := manager.deps.Repo.Studios(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read which studios are paused", "error", err)
	}
	waiting, err := manager.deps.Repo.PMQueue(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the prompts that wait for the studio PMs", "error", err)
	}
	again := manager.doneAgain(ctx, interrupted.AwaitingReport, waiting)
	manager.mutex.Lock()
	for _, config := range studios {
		manager.runOf(config.ID).paused = config.Status == studio.StatusPaused
	}
	for _, stored := range waiting {
		run := manager.runOf(stored.StudioID)
		run.queue = append(run.queue, item{
			id: stored.ID, text: stored.Body, doneTask: stored.DoneTask, reminderTask: stored.ReminderTask, source: stored.SourceMessageID, handover: stored.Handover,
		})
	}
	for _, next := range again {
		run := manager.runOf(next.studioID)
		run.queue = append(run.queue, next.item)
	}
	manager.accepting = true
	for _, run := range manager.studios {
		if len(run.queue) > 0 {
			manager.pumpLocked(run)
		}
	}
	manager.mutex.Unlock()
	manager.startQueuedStudios(ctx)
	manager.alignNotice()
	looping := make(chan struct{})
	go func() {
		defer close(looping)
		manager.loop(ctx)
	}()
	return func() {
		manager.mutex.Lock()
		manager.accepting = false
		manager.mutex.Unlock()
		cancel()
		<-looping
		manager.closeAll()
		manager.group.Wait()
		manager.logWriter.flush()
	}
}

// loop keeps the time limits, the renewals and the notices every Tick, and prunes one minute after the start and every
// day.
func (manager *Manager) loop(ctx context.Context) {
	tick := manager.options.Tick
	if tick <= 0 {
		return
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	pruner := NewPruner(manager)
	prunes := make(chan struct{})
	go func() {
		defer close(prunes)
		pruner.Run(ctx)
	}()
	defer func() { <-prunes }()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			manager.CheckTimeouts(ctx)
			manager.CheckRenewals()
			manager.RetryNotices(ctx)
			manager.alignNotice()
		}
	}
}

// Recover marks every session that had not ended as failed with an interrupted event and the tasks whose worker it
// interrupted as failed, and offers the notices that were not delivered. A task whose worker had ended and that waits
// for its report stays as it is.
func (manager *Manager) Recover(ctx context.Context) error {
	_, err := manager.recover(ctx)
	return err
}

func (manager *Manager) recover(ctx context.Context) (studio.Interrupted, error) {
	interrupted, err := manager.deps.Repo.InterruptRunning(ctx, manager.now())
	if err != nil {
		return studio.Interrupted{}, fmt.Errorf("end the studio sessions of the last run: %w", err)
	}
	if interrupted.Sessions > 0 || len(interrupted.Tasks) > 0 {
		slog.InfoContext(ctx, "studio sessions interrupted by the restart", "sessions", interrupted.Sessions, "tasks", len(interrupted.Tasks))
	}
	manager.notify()
	return interrupted, nil
}

// pmItem is an item for the PM of a studio.
type pmItem struct {
	studioID int64
	item     item
}

// doneAgain are the done events, kept for a restart, of the tasks that wait for their report and for which no done
// event or reminder waits for the PM: the PM had them before the restart, and the reminder and the failure of a task
// without a report go by them, so after a restart the PM gets each once more.
func (manager *Manager) doneAgain(ctx context.Context, awaiting []studio.Task, waiting []studio.PMItem) []pmItem {
	given := map[int64]bool{}
	for _, stored := range waiting {
		given[stored.DoneTask] = true
		given[stored.ReminderTask] = true
	}
	var again []pmItem
	for _, task := range awaiting {
		if given[task.ID] {
			continue
		}
		next := pmItem{studioID: task.StudioID, item: item{text: studio.TaskEventPrompt(task, studio.EventDone, untrusted.Of(manager.doneSummary(ctx, task.ID))), doneTask: task.ID}}
		manager.persist(task.StudioID, &next.item)
		again = append(again, next)
	}
	return again
}

// doneSummary is the summary of the last done event of a task, 完成 when it has none.
func (manager *Manager) doneSummary(ctx context.Context, taskID int64) string {
	events, err := manager.deps.Repo.TaskEvents(ctx, taskID)
	if err != nil {
		slog.WarnContext(ctx, "could not read the events of a studio task that waits for its report", "task", taskID, "error", err)
	}
	for index := len(events) - 1; index >= 0; index-- {
		if events[index].Kind == studio.EventDone {
			return events[index].Summary
		}
	}
	return "完成"
}

// startQueuedStudios starts the queued tasks of every studio.
func (manager *Manager) startQueuedStudios(ctx context.Context) {
	studios, err := manager.deps.Repo.QueuedStudios(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the studios with queued tasks", "error", err)
		return
	}
	for _, studioID := range studios {
		manager.startQueued(studioID)
	}
}

func (manager *Manager) baseContext() (context.Context, error) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if manager.base == nil || !manager.accepting {
		return nil, ErrNotRunning
	}
	return manager.base, nil
}

// work is the context the work of a session runs on: it ends when the manager stops and keeps no deadline of a request.
func (manager *Manager) work() context.Context {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if manager.base == nil {
		return context.Background()
	}
	return manager.base
}

// store is the context of a write that outlives the request that caused it.
func (manager *Manager) store() context.Context { return context.WithoutCancel(manager.work()) }

// notify offers the pending notices to the coordinator in the background.
func (manager *Manager) notify() {
	if manager.options.Notifier == nil {
		return
	}
	ctx := manager.store()
	manager.group.Add(1)
	go func() {
		defer manager.group.Done()
		manager.options.Notifier.DeliverStudio(ctx)
	}()
}

// alignNotice brings the notice of the waiting decisions in line in the background.
func (manager *Manager) alignNotice() {
	if manager.options.Notice == nil {
		return
	}
	ctx := manager.store()
	manager.group.Add(1)
	go func() {
		defer manager.group.Done()
		manager.options.Notice.Align(ctx)
	}()
}

// RetryNotices offers the pending notices to the coordinator now.
func (manager *Manager) RetryNotices(ctx context.Context) {
	if manager.options.Notifier != nil {
		manager.options.Notifier.DeliverStudio(ctx)
	}
}

// closeAll stops every live session without recording an end.
func (manager *Manager) closeAll() {
	manager.mutex.Lock()
	all := make([]*live, 0, len(manager.sessions))
	for _, session := range manager.sessions {
		session.ended = true
		all = append(all, session)
	}
	manager.sessions = map[int64]*live{}
	for _, run := range manager.studios {
		run.pm = nil
	}
	manager.mutex.Unlock()
	closing := context.Background()
	for _, session := range all {
		session.endRun()
		session.cancel()
		if session.logs != nil {
			session.logs.flush()
		}
		if session.agent != nil {
			_ = session.agent.Cancel(closing)
			_ = session.agent.Close(closing)
		}
	}
}

// ModelRefused is a PM model or effort the model rules refuse.
type ModelRefused = studio.ModelRefused

// checkEditable checks what a studio is made or edited with: a provider that can run it (studio.ErrProviderRequired for
// none, *studio.ProviderRefused otherwise) and a PM model and effort the model rules accept (*ModelRefused).
func (manager *Manager) checkEditable(ctx context.Context, providerID int64, pmModel, pmEffort string) error {
	if providerID == 0 {
		return studio.ErrProviderRequired
	}
	if err := manager.deps.Providers.CheckProvider(ctx, providerID); err != nil {
		return &studio.ProviderRefused{Cause: err}
	}
	if err := manager.checkModel(ctx, optional(pmModel), optional(pmEffort)); err != nil {
		return &ModelRefused{Cause: err}
	}
	return nil
}

// checkModel checks a model and an effort with the model rules.
func (manager *Manager) checkModel(ctx context.Context, model, effort *string) error {
	if manager.deps.Models == nil {
		return nil
	}
	return manager.deps.Models.Check(ctx, model, effort)
}

func optional(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func trimmed(text *string) string {
	if text == nil {
		return ""
	}
	return strings.TrimSpace(*text)
}

// CreateStudio stores a studio and creates its folder. A provider that cannot run it is a *studio.ProviderRefused, a PM
// model or effort the model rules refuse is a *ModelRefused, and either stores nothing. A folder that cannot be made
// leaves the studio, and the next PM makes it again.
func (manager *Manager) CreateStudio(ctx context.Context, draft studio.Draft) (studio.Studio, error) {
	cleaned, err := draft.Clean()
	if err != nil {
		return studio.Studio{}, err
	}
	if err := manager.checkEditable(ctx, cleaned.ProviderID, cleaned.WindowModel, cleaned.WindowEffort); err != nil {
		return studio.Studio{}, err
	}
	created, err := manager.deps.Repo.CreateStudio(ctx, cleaned, manager.now())
	if err != nil {
		return studio.Studio{}, err
	}
	if _, err := manager.folder(created.ID); err != nil {
		return created, err
	}
	return created, nil
}

// UpdateStudio replaces the purpose, provider, PM model, PM effort and projects of a studio, with the checks of
// CreateStudio. Running sessions keep what they opened with.
func (manager *Manager) UpdateStudio(ctx context.Context, id int64, edit studio.Edit) (studio.Studio, error) {
	cleaned, err := edit.Clean()
	if err != nil {
		return studio.Studio{}, err
	}
	if err := manager.checkEditable(ctx, cleaned.ProviderID, cleaned.WindowModel, cleaned.WindowEffort); err != nil {
		return studio.Studio{}, err
	}
	current, err := manager.deps.Repo.Studio(ctx, id)
	if err != nil {
		return studio.Studio{}, err
	}
	updated, err := manager.deps.Repo.UpdateStudio(ctx, id, cleaned, manager.now())
	if err != nil {
		return studio.Studio{}, err
	}
	if !slices.Equal(current.ProjectIDs, updated.ProjectIDs) {
		manager.tellProjects(updated)
	}
	return updated, nil
}

// tellProjects queues the new project list for the PM of the studio when one is open or opening.
func (manager *Manager) tellProjects(config studio.Studio) {
	ctx := manager.store()
	running, err := manager.deps.Repo.RunningSessions(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not tell a studio PM of its projects", "studio", config.ID, "error", err)
		return
	}
	if !slices.ContainsFunc(running, func(row studio.Session) bool { return row.StudioID == config.ID && row.Role == studio.RolePM }) {
		return
	}
	folder, err := manager.folder(config.ID)
	if err != nil {
		slog.WarnContext(ctx, "could not tell a studio PM of its projects", "studio", config.ID, "error", err)
		return
	}
	manager.enqueue(config.ID, item{text: studio.ProjectsNotice(manager.access(ctx, config, folder))})
}

// access is what a session of the studio with the working folder is told it may reach.
func (manager *Manager) access(ctx context.Context, config studio.Studio, folder string) studio.Access {
	access := studio.Access{Folder: folder}
	if manager.options.Projects == nil {
		access.Unread = len(config.ProjectIDs) > 0
		return access
	}
	listed, err := manager.options.Projects.Handle(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not list the projects of a studio session", "studio", config.ID, "error", err)
		access.Unread = true
		return access
	}
	access.Projects = project.Accessible(listed, config.ProjectIDs)
	return access
}

// folder makes the folder of the studio and returns it.
func (manager *Manager) folder(studioID int64) (string, error) {
	if manager.options.DataDir == "" {
		return "", errors.New("the folder of the data is not known")
	}
	return manager.deps.Files.CreateStudioFolder(manager.options.DataDir, studioID)
}

// resolve builds the backend of the provider of the studio; the error wraps agent.ErrProviderUnusable for a studio whose
// provider is not set, does not exist or is not of kind claude-code.
func (manager *Manager) resolve(ctx context.Context, config studio.Studio) (agent.Resolved, error) {
	if config.ProviderID == nil {
		return agent.Resolved{}, fmt.Errorf("%w：工作室「%s」還沒選 AI Provider，請先選擇", agent.ErrProviderUnusable, config.Name)
	}
	return manager.deps.Providers.ResolveProvider(ctx, *config.ProviderID)
}

// abandon ends a session whose agent could not be opened.
func (manager *Manager) abandon(row studio.Session, cause error) {
	ctx := manager.store()
	_, err := manager.deps.Repo.EndSession(ctx, row.ID, studio.SessionFailed, &studio.Event{
		StudioID: row.StudioID, SessionID: row.ID, TaskID: row.TaskID, Kind: studio.EventFailed, Summary: oneLine("沒能開起來："+cause.Error(), studio.MaxSummaryChars), CreatedAt: manager.now(),
	}, manager.now())
	if err != nil {
		slog.WarnContext(ctx, "could not end a studio session that did not open", "session", row.ID, "error", err)
	}
}

// resumption is the agent session a new studio session goes on with, and the first prompt of a new one when it cannot be
// resumed.
type resumption struct {
	agentSessionID string
	otherwise      func(studio.Access) string
}

// open resolves the provider of the studio, makes its folder and opens the agent of a stored session; prompt, when not
// nil, makes its first prompt from what the session may reach. With again, the agent session it names is resumed, and
// again.otherwise makes the first prompt of a new one when that fails. A failure ends the stored session as failed.
// errStoppedWhileOpening is a session stopped meanwhile, which has ended already.
func (manager *Manager) open(row studio.Session, kind sessionKind, prompt func(studio.Access) string, again *resumption) (*live, studio.Studio, string, error) {
	ctx := manager.store()
	config, err := manager.deps.Repo.Studio(ctx, row.StudioID)
	if err == nil {
		var resolved agent.Resolved
		if resolved, err = manager.resolve(ctx, config); err == nil {
			var folder string
			if folder, err = manager.folder(row.StudioID); err == nil {
				first, otherwise, resumeID := "", "", ""
				if prompt != nil {
					access := manager.access(ctx, config, folder)
					first = prompt(access)
					if again != nil {
						resumeID, otherwise = again.agentSessionID, again.otherwise(access)
					}
				}
				var session *live
				if session, err = manager.launch(row, kind, config, folder, resolved, first, resumeID, otherwise); err == nil {
					return session, config, folder, nil
				}
			}
		}
	}
	if errors.Is(err, errStoppedWhileOpening) {
		return nil, studio.Studio{}, "", err
	}
	manager.abandon(row, err)
	return nil, studio.Studio{}, "", err
}

// launch registers a stored session, then opens its agent with the token and the gate of its role. While the agent
// opens the session can already be found, stopped and given prompts, which wait behind first; a session stopped
// meanwhile closes the agent as soon as it is open and is errStoppedWhileOpening. A sub-worker whose parent has ended is
// errParentGone. A non-empty resumeID resumes that agent session; when it cannot be, a new one is opened with otherwise
// as its first prompt in place of first.
func (manager *Manager) launch(row studio.Session, kind sessionKind, config studio.Studio, folder string, resolved agent.Resolved, first, resumeID, otherwise string) (*live, error) {
	work := manager.work()
	ctx, cancel := context.WithCancel(work)
	session := &live{row: row, kind: kind, studio: agent.StudioRef{ID: row.StudioID, Name: config.Name}, ctx: ctx, cancel: cancel}
	var tools []string
	var token string
	switch kind {
	case kindPM:
		tools = mcp.StudioPMTools()
		token, session.endRun = manager.deps.Runs.BeginStudioPM(mcp.StudioPMRun{
			Say: func(ctx context.Context, arguments mcp.StudioSayArguments) string {
				return manager.say(ctx, session, arguments)
			},
			TaskNew: func(ctx context.Context, arguments mcp.StudioTaskNewArguments) string {
				return manager.taskNew(ctx, session, arguments)
			},
			TaskSend: func(ctx context.Context, arguments mcp.StudioTaskSendArguments) string {
				return manager.taskSend(ctx, session, arguments)
			},
			Report: func(ctx context.Context, arguments mcp.StudioReportArguments) string {
				return manager.report(ctx, session, arguments)
			},
		})
	case kindWorker:
		tools = mcp.StudioWorkerTools()
		token, session.endRun = manager.deps.Runs.BeginStudioWorker(mcp.StudioWorkerRun{
			Steps: func(ctx context.Context, arguments mcp.StudioStepsArguments) string {
				return manager.steps(ctx, session, arguments)
			},
			Event: func(ctx context.Context, arguments mcp.StudioEventArguments) string {
				return manager.event(ctx, session, arguments)
			},
			AskPM: func(ctx context.Context, arguments mcp.StudioAskPMArguments) string {
				return manager.askPM(ctx, session, arguments)
			},
			Ask: func(ctx context.Context, arguments mcp.StudioAskArguments) string {
				return manager.ask(ctx, session, arguments)
			},
			Spawn: func(ctx context.Context, arguments mcp.StudioSpawnArguments) string {
				return manager.spawn(ctx, session, arguments)
			},
		})
	default:
		tools = mcp.StudioSubWorkerTools()
		token, session.endRun = manager.deps.Runs.BeginStudioSubWorker(mcp.StudioSubWorkerRun{
			Event: func(ctx context.Context, arguments mcp.StudioEventArguments) string {
				return manager.event(ctx, session, arguments)
			},
		})
	}
	var onEvent agent.EventSink
	if kind != kindPM {
		session.logs = newLogBuffer(manager, row.ID)
		onEvent = session.logs.add
	}
	if err := manager.register(session, first); err != nil {
		session.endRun()
		cancel()
		return nil, err
	}
	server := manager.options.MCPServer
	server.Token = token
	options := agent.OpenOptions{
		Cwd: folder, Mode: agent.ModeAuto, Gate: manager.gate(tools, folder, config.ProjectIDs), AskBeforeEveryTool: agent.AsksBeforeEveryTool(resolved),
		Model: optional(row.Model), Effort: optional(row.Effort), MCPServers: []agent.MCPServer{server}, OnEvent: onEvent,
	}
	var opened agent.Session
	var err error
	if resumeID != "" {
		if opened, err = resolved.Backend.Resume(ctx, resumeID, options); err != nil && ctx.Err() == nil {
			slog.WarnContext(work, "could not resume the agent session of a studio task; opening a new one", "session", row.ID, "error", err)
			resumeID = ""
			manager.mutex.Lock()
			if len(session.queue) > 0 {
				session.queue[0] = otherwise
			}
			manager.mutex.Unlock()
		}
	}
	if resumeID == "" {
		opened, err = resolved.Backend.Open(ctx, options)
	}
	manager.mutex.Lock()
	stopped := session.ended
	if err != nil && !stopped {
		manager.unregisterLocked(session)
	}
	if err != nil || stopped {
		manager.mutex.Unlock()
		session.endRun()
		cancel()
		if opened != nil && err == nil {
			_ = opened.Cancel(context.Background())
			_ = opened.Close(context.Background())
		}
		if stopped {
			return nil, errStoppedWhileOpening
		}
		return nil, err
	}
	session.agent = opened
	session.starting = false
	manager.startPumpLocked(session)
	manager.mutex.Unlock()
	if opened.ID() != "" {
		if err := manager.deps.Repo.SetAgentSession(context.WithoutCancel(work), row.ID, opened.ID()); err != nil {
			slog.WarnContext(work, "could not record the agent session of a studio session", "session", row.ID, "error", err)
		}
	}
	return session, nil
}

// register makes a session found by the stops, the timeouts and the pushes before its agent opens, with first as its
// first prompt; a PM becomes the PM of its studio. A sub-worker of a parent that has ended is errParentGone.
func (manager *Manager) register(session *live, first string) error {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if !manager.accepting {
		return ErrNotRunning
	}
	if session.kind == kindSub {
		parent := manager.sessions[*session.row.ParentID]
		if parent == nil || parent.ended {
			return errParentGone
		}
	}
	session.starting = true
	if first != "" {
		session.queue = append(session.queue, first)
	}
	manager.sessions[session.row.ID] = session
	if session.kind == kindPM {
		manager.runOf(session.row.StudioID).pm = session
	}
	return nil
}

// unregisterLocked forgets a session that did not open; the caller holds the mutex.
func (manager *Manager) unregisterLocked(session *live) {
	session.ended = true
	session.queue = nil
	delete(manager.sessions, session.row.ID)
	if run := manager.studios[session.row.StudioID]; run != nil && run.pm == session {
		run.pm = nil
	}
}

// startPumpLocked runs the queue of a worker or sub-worker that has prompts and is not running them; the caller holds
// the mutex.
func (manager *Manager) startPumpLocked(session *live) {
	if session.kind == kindPM || session.ended || session.starting || session.pumping || len(session.queue) == 0 || !manager.accepting {
		return
	}
	session.pumping = true
	manager.group.Add(1)
	go manager.pumpWorker(session)
}

// gate is the gate of a session offered tools: the one of a schedule, with the tools allowed and every other telebrain
// tool reserved. Its files are those of the folder and of the projects.
func (manager *Manager) gate(tools []string, folder string, projectIDs []int64) agent.PermissionGate {
	titles := func(tools []string) []string {
		var all []string
		for _, tool := range tools {
			all = append(all, mcp.PermissionTitles(tool)...)
		}
		return all
	}
	return scheduler.NewRunGate(titles(tools), titles(mcp.StudioReservedTools(tools)), manager.options.MCPServer.Name, manager.options.Rules(folder, projectIDs), manager.deps.Audit)
}

// record stores an event of a live session.
func (manager *Manager) record(session *live, kind studio.EventKind, summary string) {
	_, err := manager.deps.Repo.AppendEvent(manager.store(), studio.Event{
		StudioID: session.row.StudioID, SessionID: session.row.ID, TaskID: session.row.TaskID, Kind: kind, Summary: summary, CreatedAt: manager.now(),
	})
	if err != nil {
		slog.WarnContext(manager.work(), "could not store a studio event", "session", session.row.ID, "kind", kind, "error", err)
	}
}

// system adds a system line to the PM conversation of a studio.
func (manager *Manager) system(studioID int64, line string) {
	_, err := manager.deps.Repo.AppendMessage(manager.store(), studio.Message{
		StudioID: studioID, Role: studio.MessageSystem, Body: oneLine(line, studio.MaxMessageChars), CreatedAt: manager.now(),
	})
	if err != nil {
		slog.WarnContext(manager.work(), "could not add a system line to a studio", "studio", studioID, "error", err)
	}
}

// turnContext is the context of a turn of the session: its run kind and studio, ended with the session.
func (manager *Manager) turnContext(session *live, kind agent.RunKind) context.Context {
	return agent.WithStudioRef(agent.WithRunKind(session.ctx, kind), session.studio)
}

// turn runs one turn of the session and leaves it idle.
func (manager *Manager) turn(session *live, prompt string) (agent.Finished, error) {
	manager.setStatus(session, studio.SessionRunning)
	kind := agent.RunStudioWorker
	if session.kind == kindPM {
		kind = agent.RunStudioWindow
	}
	finished, err := session.agent.Prompt(manager.turnContext(session, kind), prompt)
	if session.logs != nil {
		session.logs.flush()
	}
	if err == nil && !manager.isEnded(session) {
		manager.setStatus(session, studio.SessionIdle)
	}
	return finished, err
}

func (manager *Manager) setStatus(session *live, status studio.SessionStatus) {
	if _, err := manager.deps.Repo.SetStatus(manager.store(), session.row.ID, status, manager.now()); err != nil {
		slog.WarnContext(manager.work(), "could not move a studio session to a new status", "session", session.row.ID, "status", status, "error", err)
	}
}

// isEnded tells whether the session has ended.
func (manager *Manager) isEnded(session *live) bool {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	return session.ended
}

// conclude ends a live session once: its token is revoked, its turn cancelled when abort is set, its status and last
// event stored, its agent session closed. It returns false when the session had ended already, whether in this process
// or by another writer of its status.
func (manager *Manager) conclude(session *live, status studio.SessionStatus, event *studio.Event, abort bool) bool {
	manager.mutex.Lock()
	if session.ended {
		manager.mutex.Unlock()
		return false
	}
	session.ended = true
	session.queue = nil
	delete(manager.sessions, session.row.ID)
	if run := manager.studios[session.row.StudioID]; run != nil && run.pm == session {
		run.pm = nil
	}
	manager.mutex.Unlock()
	ctx := manager.store()
	session.endRun()
	session.cancel()
	if abort && session.agent != nil {
		_ = session.agent.Cancel(ctx)
	}
	if session.logs != nil {
		session.logs.flush()
	}
	if event != nil {
		event.StudioID, event.SessionID, event.TaskID, event.CreatedAt = session.row.StudioID, session.row.ID, session.row.TaskID, manager.now()
	}
	changed, err := manager.deps.Repo.EndSession(ctx, session.row.ID, status, event, manager.now())
	if err != nil {
		slog.WarnContext(ctx, "could not end a studio session with its last event", "session", session.row.ID, "error", err)
		changed, err = manager.deps.Repo.SetStatus(ctx, session.row.ID, status, manager.now())
		if err != nil {
			slog.WarnContext(ctx, "could not end a studio session", "session", session.row.ID, "error", err)
		}
	}
	if session.agent != nil {
		_ = session.agent.Close(ctx)
	}
	return changed || err != nil
}

// childrenOf are the live sessions a session opened: the sub-workers of a worker or of a sub-worker.
func (manager *Manager) childrenOf(parent *live) []*live {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	var children []*live
	for _, session := range manager.sessions {
		if session.kind != kindPM && session.row.ParentID != nil && *session.row.ParentID == parent.row.ID && !session.ended {
			children = append(children, session)
		}
	}
	slices.SortFunc(children, func(left, right *live) int { return int(left.row.ID - right.row.ID) })
	return children
}

// stopTree stops the live sub-workers under a session, deepest first, each with a stopped event with the reason.
func (manager *Manager) stopTree(parent *live, reason string) {
	for _, child := range manager.childrenOf(parent) {
		manager.stopTree(child, reason)
		manager.conclude(child, studio.SessionStopped, &studio.Event{Kind: studio.EventStopped, Summary: reason}, true)
	}
}

// oneLine is the text on one line cut to limit characters.
func oneLine(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}
