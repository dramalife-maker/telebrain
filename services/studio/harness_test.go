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
}

func (session *fakeSession) ID() string { return session.id }

func (session *fakeSession) Prompt(ctx context.Context, text string) (agent.Finished, error) {
	session.mutex.Lock()
	session.prompts = append(session.prompts, text)
	session.kinds = append(session.kinds, agent.RunKindOf(ctx))
	ref, _ := agent.StudioRefOf(ctx)
	session.studios = append(session.studios, ref)
	session.mutex.Unlock()
	script := session.backend.script
	if script == nil {
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	if err := script(session, ctx, text); err != nil {
		return agent.Finished{}, err
	}
	return agent.Finished{StopReason: "end_turn"}, nil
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
}

func (backend *fakeBackend) Open(_ context.Context, options agent.OpenOptions) (agent.Session, error) {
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

func (backend *fakeBackend) Resume(context.Context, string, agent.OpenOptions) (agent.Session, error) {
	return nil, errors.New("studio sessions never resume")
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

// fakeNotifier counts the deliveries asked for and runs deliver, when set, each time.
type fakeNotifier struct {
	calls   atomic.Int64
	deliver func(ctx context.Context)
}

func (notifier *fakeNotifier) DeliverStudio(ctx context.Context) {
	notifier.calls.Add(1)
	if notifier.deliver != nil {
		notifier.deliver(ctx)
	}
}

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
	harness.handler = mcp.NewHandler(nil, mcp.NewMessageTools(relay.New()), nil, nil, nil, nil, nil, harness.runs)
	harness.notices = studioservice.NewNotices(harness.repo)
	var managerRepo studiodomain.Repository = harness.repo
	if settings.repo != nil {
		managerRepo = settings.repo(harness.repo)
	}
	harness.manager = studioservice.NewManager(studioservice.Dependencies{
		Repo: managerRepo, Providers: fakeProviders{backend: harness.backend}, Runs: harness.runs, Files: agenthome.Files{}, Models: fakeModels{}, Now: harness.clock.Now,
	}, studioservice.Options{
		DataDir: harness.dataDir,
		Rules: func(folder string, projectIDs []int64) scheduler.RunRules {
			return brain.NewHomeGate(folder, projectIDs, harness.projects, nil)
		},
		MCPServer: agent.MCPServer{Name: mcp.ServerName, URL: "http://127.0.0.1:1/mcp"},
		Notifier:  harness.notifier,
		Limits:    settings.limits,
	})
	if !settings.unstarted {
		t.Cleanup(harness.manager.Start(ctx))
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

const reportArguments = `{"conclusion":"TODO 已整理成 12 項","summary":"整理了三個專案","blocker":"","needs_decision":false,"evidence":["TODO.md"]}`

type turnScript = func(session *fakeSession, ctx context.Context, prompt string) error

// useScripts runs window for the turns of windows and worker for the turns of workers; nil holds the turn open until it
// is cancelled.
func (h *harness) useScripts(window, worker turnScript) {
	h.t.Helper()
	hold := func(session *fakeSession, ctx context.Context, _ string) error { return session.hold(ctx, nil) }
	if window == nil {
		window = hold
	}
	if worker == nil {
		worker = hold
	}
	h.backend.script = func(session *fakeSession, ctx context.Context, prompt string) error {
		if agent.RunKindOf(ctx) == agent.RunStudioWorker {
			return worker(session, ctx, prompt)
		}
		return window(session, ctx, prompt)
	}
}

// assign makes studio "整理" (when it does not exist yet) and gives it a task.
func (h *harness) assign(task string) (studiodomain.Studio, studiodomain.Session) {
	h.t.Helper()
	studios, err := h.repo.Studios(h.ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	created := studiodomain.Studio{}
	if len(studios) > 0 {
		created = studios[0]
	} else {
		created = h.newStudio("整理")
	}
	window, err := h.manager.Assign(h.ctx, created.ID, task)
	if err != nil {
		h.t.Fatal(err)
	}
	return created, window
}

// workers are the sessions of the studio that are workers.
func (h *harness) workers(studioID int64) []studiodomain.Session {
	h.t.Helper()
	sessions, err := h.repo.Sessions(h.ctx, studioID)
	if err != nil {
		h.t.Fatal(err)
	}
	var workers []studiodomain.Session
	for _, row := range sessions {
		if row.Role == studiodomain.RoleWorker {
			workers = append(workers, row)
		}
	}
	return workers
}

// spawnOnce is a window script that opens one worker on its first turn and then keeps every turn open.
func spawnOnce(h *harness, arguments string, answer *string) turnScript {
	var once sync.Once
	return func(session *fakeSession, ctx context.Context, _ string) error {
		once.Do(func() { *answer = h.call(session, "studio_spawn", arguments) })
		return session.hold(ctx, nil)
	}
}

// spawnThenWait is a window script that opens one worker on its first turn and ends every turn at once, so the window
// waits for its worker.
func spawnThenWait(h *harness, arguments string) turnScript {
	var once sync.Once
	return func(session *fakeSession, _ context.Context, _ string) error {
		once.Do(func() { h.call(session, "studio_spawn", arguments) })
		return nil
	}
}
