package studio_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	"telebrain/domain/agent"
	"telebrain/domain/project"
	"telebrain/domain/relay"
	studiodomain "telebrain/domain/studio"
	"telebrain/services/agenthome"
	"telebrain/services/brain"
	"telebrain/services/mcp"
	"telebrain/services/scheduler"
	studioservice "telebrain/services/studio"

	"gorm.io/gorm"

	"pkg/rdbms"
	"pkg/taipei"

	domainfiles "telebrain/domain/agenthome"
)

var _ domainfiles.Files = agenthome.Files{}

// clock is a time the test moves.
type clock struct {
	mutex sync.Mutex
	now   time.Time
}

func (c *clock) Now() time.Time {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.now
}

func (c *clock) Advance(duration time.Duration) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.now = c.now.Add(duration)
}

// blockOpen makes the n-th Open wait until release is closed; entered is closed when it starts waiting.
func (backend *fakeBackend) blockOpen(n int) (entered, release chan struct{}) {
	entered, release = make(chan struct{}), make(chan struct{})
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	backend.beforeOpen = func(current int) {
		if current == n {
			close(entered)
			<-release
		}
	}
	return entered, release
}

// setOpenErr makes every later Open fail with err; nil lets them open again.
func (backend *fakeBackend) setOpenErr(err error) {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	backend.openErr = err
}

// fakeSession is an agent session whose turns the test scripts.
type fakeSession struct {
	id      string
	options agent.OpenOptions
	backend *fakeBackend

	mutex     sync.Mutex
	prompts   []string
	kinds     []agent.RunKind
	studios   []agent.StudioRef
	cancelled chan struct{}
	closed    atomic.Bool
	cancel    sync.Once
	// holdCancel, when set, makes Cancel wait until it is closed.
	holdCancel chan struct{}
	// role is pm, worker or sub, known from the first turn.
	role string
	// usage is what the next turns report.
	usage *agent.Usage
}

// Roles of the fake sessions, known from their first turn.
const (
	rolePM     = "pm"
	roleWorker = "worker"
	roleSub    = "sub"
)

// subMarker is in the first prompt of a sub-worker only.
const subMarker = "你是工作室 worker 開的子 worker"

// roleOf is the role of the session; empty before its first turn.
func (session *fakeSession) roleOf() string {
	session.mutex.Lock()
	defer session.mutex.Unlock()
	return session.role
}

// setUsage makes the next turns report input tokens read.
func (session *fakeSession) setUsage(input int64) {
	session.mutex.Lock()
	defer session.mutex.Unlock()
	session.usage = &agent.Usage{InputTokens: &input}
}

// emit sends an update of the session to its sink.
func (session *fakeSession) emit(event agent.Event) {
	if session.options.OnEvent != nil {
		session.options.OnEvent(event)
	}
}

func (session *fakeSession) ID() string { return session.id }

func (session *fakeSession) Prompt(ctx context.Context, text string) (agent.Finished, error) {
	session.mutex.Lock()
	session.prompts = append(session.prompts, text)
	session.kinds = append(session.kinds, agent.RunKindOf(ctx))
	ref, _ := agent.StudioRefOf(ctx)
	session.studios = append(session.studios, ref)
	if session.role == "" {
		switch {
		case agent.RunKindOf(ctx) == agent.RunStudioWindow:
			session.role = rolePM
		case strings.Contains(text, subMarker):
			session.role = roleSub
		default:
			session.role = roleWorker
		}
	}
	session.mutex.Unlock()
	session.backend.mutex.Lock()
	script := session.backend.script
	session.backend.mutex.Unlock()
	if script != nil {
		if err := script(session, ctx, text); err != nil {
			return agent.Finished{}, err
		}
	}
	session.mutex.Lock()
	usage := session.usage
	session.mutex.Unlock()
	return agent.Finished{StopReason: "end_turn", Usage: usage}, nil
}

func (session *fakeSession) Cancel(context.Context) error {
	session.cancel.Do(func() { close(session.cancelled) })
	if session.holdCancel != nil {
		<-session.holdCancel
	}
	return nil
}

func (session *fakeSession) Close(context.Context) error {
	session.closed.Store(true)
	return nil
}

// promptTexts are the prompts the session was given.
func (session *fakeSession) promptTexts() []string {
	session.mutex.Lock()
	defer session.mutex.Unlock()
	return append([]string(nil), session.prompts...)
}

// hold blocks until the turn is cancelled, its context ends or release is closed.
func (session *fakeSession) hold(ctx context.Context, release <-chan struct{}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-session.cancelled:
		return errors.New("cancelled")
	case <-release:
		return nil
	}
}

// fakeBackend opens fakeSessions and runs script for every turn.
type fakeBackend struct {
	mutex    sync.Mutex
	sessions []*fakeSession
	script   func(session *fakeSession, ctx context.Context, prompt string) error
	openErr  error
	opened   chan *fakeSession
	// beforeOpen, when set, runs before the n-th Open, 1-based, outside the lock; it may block.
	beforeOpen func(n int)
	opens      atomic.Int64
	// resumable lets Resume open a session with the id asked for; resumed are the ids asked for.
	resumable bool
	resumed   []string
}

func (backend *fakeBackend) Open(_ context.Context, options agent.OpenOptions) (agent.Session, error) {
	n := int(backend.opens.Add(1))
	backend.mutex.Lock()
	before := backend.beforeOpen
	backend.mutex.Unlock()
	if before != nil {
		before(n)
	}
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	if backend.openErr != nil {
		return nil, backend.openErr
	}
	session := &fakeSession{id: fmt.Sprintf("acp-%d", len(backend.sessions)+1), options: options, backend: backend, cancelled: make(chan struct{})}
	backend.sessions = append(backend.sessions, session)
	if backend.opened != nil {
		backend.opened <- session
	}
	return session, nil
}

func (backend *fakeBackend) Resume(_ context.Context, id string, options agent.OpenOptions) (agent.Session, error) {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	backend.resumed = append(backend.resumed, id)
	if !backend.resumable {
		return nil, errors.New("agent 回報錯誤 -32002：Resource not found")
	}
	session := &fakeSession{id: id, options: options, backend: backend, cancelled: make(chan struct{})}
	backend.sessions = append(backend.sessions, session)
	return session, nil
}

// resumedIDs are the agent session ids Resume was asked for.
func (backend *fakeBackend) resumedIDs() []string {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	return append([]string(nil), backend.resumed...)
}

// session is the n-th opened session, 1-based.
func (backend *fakeBackend) session(n int) *fakeSession {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	if n > len(backend.sessions) {
		return nil
	}
	return backend.sessions[n-1]
}

func (backend *fakeBackend) count() int {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	return len(backend.sessions)
}

// Provider ids of the fake settings: claudeProviderID is a claude-code provider, codexProviderID one of another kind;
// any other id does not exist. No agent of any name exists.
const (
	claudeProviderID int64 = 7
	codexProviderID  int64 = 8
)

type fakeProviders struct{ backend *fakeBackend }

func (providers fakeProviders) CheckProvider(_ context.Context, id int64) error {
	switch id {
	case claudeProviderID:
		return nil
	case codexProviderID:
		return fmt.Errorf("%w：AI Provider「Codex」的類型是 codex，這裡只能用 claude-code，請重新選擇", agent.ErrProviderUnusable)
	}
	return fmt.Errorf("%w：AI Provider #%d 不存在，請重新選擇", agent.ErrProviderUnusable, id)
}

func (providers fakeProviders) ResolveProvider(ctx context.Context, id int64) (agent.Resolved, error) {
	if err := providers.CheckProvider(ctx, id); err != nil {
		return agent.Resolved{}, err
	}
	return agent.Resolved{Backend: providers.backend, Provider: "Claude 工作室"}, nil
}

// fakeModels allows the models sonnet and opus and any effort of letters.
type fakeModels struct{}

func (fakeModels) Check(_ context.Context, model, effort *string) error {
	if model != nil && *model != "sonnet" && *model != "opus" {
		return fmt.Errorf("模型 %q 不在已啟用的 claude-code 模型裡", *model)
	}
	if effort != nil && strings.ContainsAny(*effort, " ;&|") {
		return fmt.Errorf("effort %q 不合格", *effort)
	}
	return nil
}

// fakeNotifier counts the deliveries asked for.
type fakeNotifier struct{ calls atomic.Int64 }

func (notifier *fakeNotifier) DeliverStudio(context.Context) { notifier.calls.Add(1) }

// fakeProjects lists the projects the gate reads.
type fakeProjects struct{ projects []project.Project }

func (lister fakeProjects) Handle(context.Context) ([]project.Project, error) {
	return lister.projects, nil
}

type harness struct {
	t        *testing.T
	ctx      context.Context
	repo     *repository.StudioRepository
	runs     *mcp.RunRegistry
	handler  http.Handler
	backend  *fakeBackend
	notifier *fakeNotifier
	clock    *clock
	manager  *studioservice.Manager
	db       *gorm.DB
	dataDir  string
	projects *fakeProjects
	notices  *studioservice.Notices
	// telegram is where the notice of the waiting decisions is sent, with sound at any hour.
	telegram *fakeChannel
	// home keeps the owner's messages of the main conversation; claim is what Options.ClaimHandover answers.
	home  *repository.HomeMessageRepository
	claim atomic.Pointer[error]
	// stopClaim is what Options.ClaimStop answers; givenBack counts the claims given back.
	stopClaim atomic.Pointer[error]
	givenBack atomic.Int32
	// build makes a manager on the same database and fakes; stop stops the started one.
	build func() *studioservice.Manager
	stop  func()
}

// restart stops the running manager and starts a new one on the same database, as a restart of telebrain does.
func (h *harness) restart() {
	h.t.Helper()
	if h.stop != nil {
		h.stop()
	}
	h.manager = h.build()
	h.stop = h.manager.Start(h.ctx)
}

type harnessOptions struct {
	limits    studiodomain.Limits
	unstarted bool
	// repo, when set, is what the manager reads and writes through instead of the repository itself.
	repo func(*repository.StudioRepository) studiodomain.Repository
}

func newHarness(t *testing.T, options ...func(*harnessOptions)) *harness {
	t.Helper()
	settings := harnessOptions{limits: studiodomain.DefaultLimits}
	for _, option := range options {
		option(&settings)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "studio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	harness := &harness{
		t: t, ctx: ctx, repo: repository.NewStudioRepository(db), runs: mcp.NewRunRegistry(), backend: &fakeBackend{}, notifier: &fakeNotifier{},
		clock: &clock{now: time.Date(2026, 12, 18, 10, 0, 0, 0, taipei.Location)}, dataDir: filepath.Join(t.TempDir(), "data"), db: db, projects: &fakeProjects{},
	}
	harness.handler = mcp.NewHandler(nil, mcp.NewMessageTools(relay.New()), nil, nil, nil, nil, nil, harness.runs, nil)
	harness.notices = studioservice.NewNotices(harness.repo)
	harness.home = repository.NewHomeMessageRepository(db)
	harness.telegram = &fakeChannel{}
	var managerRepo studiodomain.Repository = harness.repo
	if settings.repo != nil {
		managerRepo = settings.repo(harness.repo)
	}
	harness.build = func() *studioservice.Manager {
		return studioservice.NewManager(studioservice.Dependencies{
			Repo: managerRepo, Providers: fakeProviders{backend: harness.backend}, Runs: harness.runs, Files: agenthome.Files{}, Models: fakeModels{}, Now: harness.clock.Now,
			HomeMessages: harness.home,
		}, studioservice.Options{
			DataDir:  harness.dataDir,
			Projects: harness.projects,
			Rules: func(folder string, projectIDs []int64) scheduler.RunRules {
				return brain.NewHomeGate(folder, projectIDs, harness.projects, nil)
			},
			MCPServer: agent.MCPServer{Name: mcp.ServerName, URL: "http://127.0.0.1:1/mcp"},
			Notifier:  harness.notifier,
			Notice: studioservice.NewDecisionNotice(studioservice.NoticeOptions{
				Waiting: managerRepo.Decisions, Store: repository.NewDecisionNoticeRepository(db), Channel: harness.telegram, ChatID: 1001, MiniAppURL: "https://tb.example.com",
				Audible: func(context.Context, time.Time) bool { return true }, Now: harness.clock.Now,
			}),
			ClaimHandover: func([]int64) error {
				if refusal := harness.claim.Load(); refusal != nil {
					return *refusal
				}
				return nil
			},
			ClaimStop: func([]int64) (func(), error) {
				if refusal := harness.stopClaim.Load(); refusal != nil {
					return nil, *refusal
				}
				return func() { harness.givenBack.Add(1) }, nil
			},
			Limits: settings.limits,
		})
	}
	harness.manager = harness.build()
	t.Cleanup(func() {
		if harness.stop != nil {
			harness.stop()
		}
	})
	if !settings.unstarted {
		harness.stop = harness.manager.Start(ctx)
	}
	return harness
}

// addProject stores a project row with the id, so a studio can have it; what the gate reads of it is h.projects.
func (h *harness) addProject(id int64) {
	h.t.Helper()
	name := fmt.Sprintf("project-%d", id)
	if err := h.db.WithContext(h.ctx).Exec(`INSERT INTO projects (id, name, path, description, enabled, writable) VALUES (?, ?, ?, '', 1, 1)`, id, name, `C:\`+name).Error; err != nil {
		h.t.Fatal(err)
	}
}

// newStudio makes a studio through the manager, with its folder.
func (h *harness) newStudio(name string) studiodomain.Studio {
	h.t.Helper()
	created, err := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: name, Purpose: "測試", ProviderID: claudeProviderID, WindowModel: "opus", WindowEffort: "high"})
	if err != nil {
		h.t.Fatal(err)
	}
	return created
}

// call runs an MCP tool with the token the session was opened with.
func (h *harness) call(session *fakeSession, tool, arguments string) string {
	h.t.Helper()
	token := session.options.MCPServers[0].Token
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, arguments)
	request := httptest.NewRequestWithContext(h.ctx, http.MethodPost, "/mcp", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	h.handler.ServeHTTP(recorder, request)
	content, _ := io.ReadAll(recorder.Result().Body)
	return string(content)
}

// waitFor waits until condition holds, a state the test drives with its scripts and not a time that has to pass.
func (h *harness) waitFor(what string, condition func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// waitSession waits for the n-th opened session.
func (h *harness) waitSession(n int) *fakeSession {
	h.t.Helper()
	h.waitFor(fmt.Sprintf("session %d to open", n), func() bool { return h.backend.session(n) != nil })
	return h.backend.session(n)
}

func (h *harness) session(id int64) studiodomain.Session {
	h.t.Helper()
	row, err := h.repo.Session(h.ctx, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return row
}

// waitEnded waits until the session has ended and returns it.
func (h *harness) waitEnded(id int64) studiodomain.Session {
	h.t.Helper()
	h.waitFor(fmt.Sprintf("session %d to end", id), func() bool { return !h.session(id).Running() })
	return h.session(id)
}

func (h *harness) kinds(sessionID int64) []studiodomain.EventKind {
	h.t.Helper()
	events, err := h.repo.Events(h.ctx, sessionID)
	if err != nil {
		h.t.Fatal(err)
	}
	kinds := make([]studiodomain.EventKind, 0, len(events))
	for _, event := range events {
		kinds = append(kinds, event.Kind)
	}
	return kinds
}

func (h *harness) events(sessionID int64) []studiodomain.Event {
	h.t.Helper()
	events, err := h.repo.Events(h.ctx, sessionID)
	if err != nil {
		h.t.Fatal(err)
	}
	return events
}

func (h *harness) running() []studiodomain.Session {
	h.t.Helper()
	running, err := h.repo.RunningSessions(h.ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	return running
}

// reportOf is the arguments of studio_report for a task.
func reportOf(taskID int64) string {
	return fmt.Sprintf(`{"task_id":%d,"conclusion":"TODO 已整理成 12 項","summary":"整理了三個專案","blocker":"","needs_decision":false,"evidence":["TODO.md"]}`, taskID)
}

type turnScript = func(session *fakeSession, ctx context.Context, prompt string) error

// holdTurn keeps the turn open until it is cancelled.
func holdTurn(session *fakeSession, ctx context.Context, _ string) error {
	return session.hold(ctx, nil)
}

// useScripts runs pm for the turns of PMs, worker for those of workers and sub for those of sub-workers; nil ends the
// turn at once.
func (h *harness) useScripts(pm, worker, sub turnScript) {
	h.t.Helper()
	pick := map[string]turnScript{rolePM: pm, roleWorker: worker, roleSub: sub}
	h.backend.mutex.Lock()
	defer h.backend.mutex.Unlock()
	h.backend.script = func(session *fakeSession, ctx context.Context, prompt string) error {
		if script := pick[session.roleOf()]; script != nil {
			return script(session, ctx, prompt)
		}
		return nil
	}
}

// say sends an owner message to the PM of the studio.
func (h *harness) say(studioID int64, text string) studiodomain.Message {
	h.t.Helper()
	message, err := h.manager.OwnerMessage(h.ctx, studioID, text)
	if err != nil {
		h.t.Fatal(err)
	}
	return message
}

func (h *harness) task(id int64) studiodomain.Task {
	h.t.Helper()
	task, err := h.repo.Task(h.ctx, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return task
}

// statusOf is the status of a task, empty while it does not exist.
func (h *harness) statusOf(id int64) studiodomain.TaskStatus {
	task, err := h.repo.Task(h.ctx, id)
	if err != nil {
		return ""
	}
	return task.Status
}

func (h *harness) tasks(studioID int64) []studiodomain.Task {
	h.t.Helper()
	tasks, err := h.repo.Tasks(h.ctx, studioID)
	if err != nil {
		h.t.Fatal(err)
	}
	return tasks
}

// messages are the PM conversation of the studio, oldest first.
func (h *harness) messages(studioID int64) []studiodomain.Message {
	h.t.Helper()
	messages, err := h.repo.Messages(h.ctx, studioID, 0, 100)
	if err != nil {
		h.t.Fatal(err)
	}
	return messages
}

// taskEvents are the events of a task, oldest first.
func (h *harness) taskEvents(taskID int64) []studiodomain.Event {
	h.t.Helper()
	events, err := h.repo.TaskEvents(h.ctx, taskID)
	if err != nil {
		h.t.Fatal(err)
	}
	return events
}

// withRole are the opened sessions that had a turn as role, in the order they opened.
func (h *harness) withRole(role string) []*fakeSession {
	h.backend.mutex.Lock()
	all := append([]*fakeSession(nil), h.backend.sessions...)
	h.backend.mutex.Unlock()
	var found []*fakeSession
	for _, session := range all {
		if session.roleOf() == role {
			found = append(found, session)
		}
	}
	return found
}

// waitRole waits for the n-th session of role, 1-based.
func (h *harness) waitRole(role string, n int) *fakeSession {
	h.t.Helper()
	h.waitFor(fmt.Sprintf("%s %d", role, n), func() bool { return len(h.withRole(role)) >= n })
	return h.withRole(role)[n-1]
}

// waitWorker waits for the worker or sub-worker whose first prompt starts with task.
func (h *harness) waitWorker(task string) *fakeSession {
	h.t.Helper()
	var found *fakeSession
	h.waitFor("the worker of "+task, func() bool {
		for _, role := range []string{roleWorker, roleSub} {
			for _, session := range h.withRole(role) {
				if prompts := session.promptTexts(); len(prompts) > 0 && strings.HasPrefix(prompts[0], task) {
					found = session
					return true
				}
			}
		}
		return false
	})
	return found
}

// waitPrompt waits for a prompt of the session that contains text and returns it.
func (h *harness) waitPrompt(session *fakeSession, text string) string {
	h.t.Helper()
	found := ""
	h.waitFor(fmt.Sprintf("a prompt with %q", text), func() bool {
		for _, prompt := range session.promptTexts() {
			if strings.Contains(prompt, text) {
				found = prompt
				return true
			}
		}
		return false
	})
	return found
}

// promptsWith counts the prompts of the session that contain text.
func promptsWith(session *fakeSession, text string) int {
	count := 0
	for _, prompt := range session.promptTexts() {
		if strings.Contains(prompt, text) {
			count++
		}
	}
	return count
}

// once runs action the first time a prompt contains text.
func once(text string, action func(session *fakeSession)) turnScript {
	var done sync.Once
	return func(session *fakeSession, _ context.Context, prompt string) error {
		if strings.Contains(prompt, text) {
			done.Do(func() { action(session) })
		}
		return nil
	}
}

// answers collects the answers of tool calls a script makes.
type answers struct {
	mutex sync.Mutex
	got   []string
}

func (collected *answers) add(answer string) {
	collected.mutex.Lock()
	defer collected.mutex.Unlock()
	collected.got = append(collected.got, answer)
}

func (collected *answers) all() []string {
	collected.mutex.Lock()
	defer collected.mutex.Unlock()
	return append([]string(nil), collected.got...)
}

// sessionsOf are the stored sessions of the studio.
func (h *harness) sessionsOf(studioID int64) []studiodomain.Session {
	h.t.Helper()
	sessions, err := h.repo.Sessions(h.ctx, studioID)
	if err != nil {
		h.t.Fatal(err)
	}
	return sessions
}
