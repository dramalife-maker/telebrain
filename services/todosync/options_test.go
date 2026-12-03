package todosync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	"telebrain/domain/event"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"

	"pkg/rdbms"
)

var fetchTime = time.Date(2026, 12, 2, 10, 0, 0, 0, time.FixedZone("taipei", 8*3600))

type remoteCall struct {
	tool string
	args map[string]any
}

// scriptedRemote answers CallTool by tool name; a call can be held until gate closes, and onCall runs before the answer.
type scriptedRemote struct {
	mutex   sync.Mutex
	calls   []remoteCall
	results map[string]todosync.ToolResult
	errs    map[string]error
	entered chan struct{}
	gate    chan struct{}
	onCall  func(tool string)
}

func (remote *scriptedRemote) ListTools(context.Context, string, string) ([]todosync.RemoteTool, error) {
	return nil, errors.New("not scripted")
}

func (remote *scriptedRemote) CallTool(_ context.Context, _, _, name string, arguments map[string]any) (todosync.ToolResult, error) {
	remote.mutex.Lock()
	remote.calls = append(remote.calls, remoteCall{tool: name, args: arguments})
	result, failure, entered, gate, onCall := remote.results[name], remote.errs[name], remote.entered, remote.gate, remote.onCall
	remote.mutex.Unlock()
	if entered != nil {
		entered <- struct{}{}
	}
	if gate != nil {
		<-gate
	}
	if onCall != nil {
		onCall(name)
	}
	return result, failure
}

func (remote *scriptedRemote) called() []remoteCall {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()
	return slices.Clone(remote.calls)
}

func (remote *scriptedRemote) script(tool string, result todosync.ToolResult, failure error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()
	remote.results[tool], remote.errs[tool] = result, failure
}

func projects(count int) todosync.ToolResult {
	items := make([]any, count)
	for index := range items {
		items[index] = map[string]any{"id": fmt.Sprintf("p-%d", index+1), "name": fmt.Sprintf("專案 %d", index+1)}
	}
	return todosync.ToolResult{Structured: map[string]any{"projects": items}}
}

type optionsFixture struct {
	ctx        context.Context
	repository *repository.SyncRepository
	remote     *scriptedRemote
	fetcher    *OptionsFetcher
	id         int64
}

const connectorToken = "secret-abcd"

func source(tool string) *todosync.OptionsSource {
	return &todosync.OptionsSource{Tool: tool, Args: map[string]any{"archived": false}, ListPath: "projects", ValuePath: "id", LabelPath: "name"}
}

func connectorWith(name string, sources ...*todosync.OptionsSource) todosync.Connector {
	open := "open"
	connector := todosync.Connector{
		Name: name, Enabled: true, URL: "http://127.0.0.1:9/mcp", Token: connectorToken, CreateTool: "create_task",
		CreateArgs: map[string]any{"name": "{{title}}"}, IDPath: "id", Statuses: todosync.StatusMap{Open: &open},
	}
	for index, option := range sources {
		connector.Params = append(connector.Params, todosync.Param{Name: fmt.Sprintf("param%d", index+1), Label: "p", OptionsSource: option})
	}
	return connector
}

func newOptionsFixture(t *testing.T, sources ...*todosync.OptionsSource) *optionsFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "options.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	store := repository.NewSyncRepository(db)
	remote := &scriptedRemote{results: map[string]todosync.ToolResult{}, errs: map[string]error{}}
	id, err := store.Add(ctx, connectorWith("Notion", sources...))
	if err != nil {
		t.Fatal(err)
	}
	return &optionsFixture{
		ctx: ctx, repository: store, remote: remote, id: id,
		fetcher: NewOptionsFetcher(store, store, remote, func() time.Time { return fetchTime }),
	}
}

func (f *optionsFixture) cached(t *testing.T, name string) todosync.ParamOptions {
	t.Helper()
	all, err := f.repository.OptionsByConnectors(f.ctx, []int64{f.id})
	if err != nil {
		t.Fatal(err)
	}
	return all[f.id][name]
}

func values(options []todosync.Option) []string {
	listed := make([]string, len(options))
	for index, option := range options {
		listed[index] = option.Value
	}
	return listed
}

// Feature: 參數選項抓取
//
//	Scenario: 存檔後的背景抓取把外部清單存成選項，呼叫使用連接器的工具與 args
//
// spectra-scenario: todo-connector-params / Projects become choices for the brain
func Test_OptionsFetcher_RefreshAsync_StoresTheListedProjects(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	f.remote.script("list_projects", projects(3), nil)

	f.fetcher.RefreshAsync(f.id)
	f.fetcher.Wait()

	cached := f.cached(t, "param1")
	calls := f.remote.called()
	if !slices.Equal(values(cached.Options), []string{"p-1", "p-2", "p-3"}) || cached.Options[1].Label != "專案 2" || cached.FetchedAt == nil || !cached.FetchedAt.Equal(fetchTime) || cached.Error != nil ||
		len(calls) != 1 || calls[0].tool != "list_projects" || calls[0].args["archived"] != false {
		t.Fatalf("cached %+v, calls %+v", cached, calls)
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 手動刷新等抓取結束才回傳；連接器不存在回 ErrNotFound；每個有來源的參數各抓一次
func Test_OptionsFetcher_Refresh_FetchesEveryParameterAndWaits(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"), source("list_owners"))
	f.remote.script("list_projects", projects(2), nil)
	f.remote.script("list_owners", projects(1), nil)

	err := f.fetcher.Refresh(f.ctx, f.id)
	missing := f.fetcher.Refresh(f.ctx, f.id+100)

	if err != nil || !errors.Is(missing, todosync.ErrNotFound) || len(f.cached(t, "param1").Options) != 2 || len(f.cached(t, "param2").Options) != 1 || len(f.remote.called()) != 2 {
		t.Fatalf("err %v, missing %v, calls %+v", err, missing, f.remote.called())
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 外部工具回傳錯誤時保留舊選項，錯誤記在參數上，之後成功就清掉
//
// spectra-scenario: todo-connector-params / Failed refresh keeps old choices
func Test_OptionsFetcher_FailedRefresh_KeepsOldOptionsAndRecordsTheError(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	f.remote.script("list_projects", projects(3), nil)
	if err := f.fetcher.Refresh(f.ctx, f.id); err != nil {
		t.Fatal(err)
	}
	f.remote.script("list_projects", todosync.ToolResult{IsError: true, Text: "project service is down"}, nil)

	err := f.fetcher.Refresh(f.ctx, f.id)

	failed := f.cached(t, "param1")
	if err != nil || len(failed.Options) != 3 || failed.Error == nil || !strings.Contains(*failed.Error, "project service is down") || failed.FetchedAt == nil {
		t.Fatalf("failed %+v, err %v", failed, err)
	}
	f.remote.script("list_projects", projects(1), nil)
	if err := f.fetcher.Refresh(f.ctx, f.id); err != nil {
		t.Fatal(err)
	}
	if recovered := f.cached(t, "param1"); recovered.Error != nil || len(recovered.Options) != 1 {
		t.Fatalf("recovered %+v", recovered)
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 連線失敗與錯誤文字裡的 token 被遮蔽；錯誤太長會截斷
func Test_OptionsFetcher_FailureMessage_HidesTheTokenAndIsCut(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	f.remote.script("list_projects", todosync.ToolResult{}, errors.New("401 for "+connectorToken))

	_ = f.fetcher.Refresh(f.ctx, f.id)
	connectionFailed := f.cached(t, "param1")
	f.remote.script("list_projects", todosync.ToolResult{IsError: true, Text: "bad token " + connectorToken}, nil)
	_ = f.fetcher.Refresh(f.ctx, f.id)
	toolFailed := f.cached(t, "param1")
	f.remote.script("list_projects", todosync.ToolResult{}, errors.New(strings.Repeat("x", 800)))
	_ = f.fetcher.Refresh(f.ctx, f.id)
	long := f.cached(t, "param1")

	for _, message := range []*string{connectionFailed.Error, toolFailed.Error, long.Error} {
		if message == nil || strings.Contains(*message, connectorToken) {
			t.Fatalf("message %v", message)
		}
	}
	if len([]rune(*long.Error)) != errorTextLimit {
		t.Fatalf("length %d", len([]rune(*long.Error)))
	}
}

// Feature: 參數選項抓取
//
//	Scenario: token 剛好跨在截斷點時，錯誤訊息不留 token 的任何片段
func Test_OptionsFetcher_FailureMessage_HidesATokenThatCrossesTheCut(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	message := strings.Repeat("x", errorTextLimit-5) + connectorToken + strings.Repeat("y", 50)
	f.remote.script("list_projects", todosync.ToolResult{}, errors.New(message))

	_ = f.fetcher.Refresh(f.ctx, f.id)

	shown := f.cached(t, "param1").Error
	if shown == nil || strings.Contains(*shown, "secret") || len([]rune(*shown)) != errorTextLimit || !strings.Contains(*shown, "••••") {
		t.Fatalf("message %v", shown)
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 外部回傳 201 筆時保留舊選項並說明上限；200 筆可以
//
// spectra-scenario: todo-connector-params / Too many items
func Test_OptionsFetcher_MoreThan200Items_KeepsOldOptionsAndStatesTheLimit(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	f.remote.script("list_projects", projects(200), nil)
	if err := f.fetcher.Refresh(f.ctx, f.id); err != nil {
		t.Fatal(err)
	}
	full := f.cached(t, "param1")
	f.remote.script("list_projects", projects(201), nil)

	err := f.fetcher.Refresh(f.ctx, f.id)

	after := f.cached(t, "param1")
	if err != nil || len(full.Options) != 200 || len(after.Options) != 200 || after.Error == nil || !strings.Contains(*after.Error, "200") {
		t.Fatalf("%d then %+v, err %v", len(full.Options), after, err)
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 清單裡有空白的值時整批不採用
func Test_OptionsFetcher_BlankValue_RejectsTheWholeBatch(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	f.remote.script("list_projects", projects(2), nil)
	if err := f.fetcher.Refresh(f.ctx, f.id); err != nil {
		t.Fatal(err)
	}
	f.remote.script("list_projects", todosync.ToolResult{Structured: map[string]any{"projects": []any{map[string]any{"id": "ok", "name": "ok"}, map[string]any{"id": " ", "name": "blank"}}}}, nil)

	_ = f.fetcher.Refresh(f.ctx, f.id)

	after := f.cached(t, "param1")
	if len(after.Options) != 2 || after.Options[0].Value != "p-1" || after.Error == nil {
		t.Fatalf("after %+v", after)
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 同一連接器同時多次刷新只呼叫外部工具一次，所有呼叫拿到同一結果
func Test_OptionsFetcher_OverlappingRefreshes_ShareOneFetch(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	f.remote.script("list_projects", projects(2), nil)
	f.remote.entered, f.remote.gate = make(chan struct{}, 8), make(chan struct{})
	results := make(chan error, 5)
	for range 5 {
		go func() { results <- f.fetcher.Refresh(f.ctx, f.id) }()
	}
	<-f.remote.entered
	for {
		f.fetcher.mutex.Lock()
		joined := f.fetcher.flights[f.id].waiters
		f.fetcher.mutex.Unlock()
		if joined == 4 {
			break
		}
		time.Sleep(time.Millisecond)
	}

	close(f.remote.gate)

	for range 5 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if calls := f.remote.called(); len(calls) != 1 || len(f.cached(t, "param1").Options) != 2 {
		t.Fatalf("calls %+v", calls)
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 不同連接器的抓取互不等待
func Test_OptionsFetcher_DifferentConnectors_FetchIndependently(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	other, err := f.repository.Add(f.ctx, connectorWith("Other", source("list_projects")))
	if err != nil {
		t.Fatal(err)
	}
	f.remote.script("list_projects", projects(1), nil)

	first, second := f.fetcher.Refresh(f.ctx, f.id), f.fetcher.Refresh(f.ctx, other)

	if first != nil || second != nil || len(f.remote.called()) != 2 {
		t.Fatalf("first %v, second %v, calls %+v", first, second, f.remote.called())
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 抓取期間來源被改掉，舊來源的結果被丟棄，用新來源重抓，新選項是新工具的結果
//
// spectra-scenario: todo-connector-params / Source changed
func Test_OptionsFetcher_SourceChangedWhileFetching_DropsTheOldResultAndFetchesAgain(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	f.remote.script("list_projects", projects(3), nil)
	f.remote.script("list_workspaces", projects(1), nil)
	changed := false
	f.remote.onCall = func(string) {
		if !changed {
			changed = true
			if err := f.repository.Replace(f.ctx, f.id, connectorWith("Notion", source("list_workspaces"))); err != nil {
				t.Error(err)
			}
		}
	}

	err := f.fetcher.Refresh(f.ctx, f.id)

	cached := f.cached(t, "param1")
	tools := []string{}
	for _, call := range f.remote.called() {
		tools = append(tools, call.tool)
	}
	if err != nil || !slices.Equal(tools, []string{"list_projects", "list_workspaces"}) || !slices.Equal(values(cached.Options), []string{"p-1"}) || cached.Error != nil {
		t.Fatalf("err %v, tools %v, cached %+v", err, tools, cached)
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 來源一直被改動時最多重抓兩次後放棄，不會無限重試，也不寫入舊結果
func Test_OptionsFetcher_SourceChangingEveryTime_GivesUpAfterThreePasses(t *testing.T) {
	f := newOptionsFixture(t, source("tool-0"))
	counter := 0
	f.remote.onCall = func(string) {
		counter++
		if err := f.repository.Replace(f.ctx, f.id, connectorWith("Notion", source(fmt.Sprintf("tool-%d", counter)))); err != nil {
			t.Error(err)
		}
	}
	for index := range 5 {
		f.remote.script(fmt.Sprintf("tool-%d", index), projects(1), nil)
	}

	err := f.fetcher.Refresh(f.ctx, f.id)

	if err != nil || len(f.remote.called()) != maxFetchPasses || len(f.cached(t, "param1").Options) != 0 {
		t.Fatalf("err %v, calls %d", err, len(f.remote.called()))
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 抓取期間連接器被刪除不算失敗，也不留下列
func Test_OptionsFetcher_ConnectorDeletedWhileFetching_IsNotAFailure(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	f.remote.script("list_projects", projects(2), nil)
	f.remote.onCall = func(string) {
		if err := f.repository.Delete(f.ctx, f.id); err != nil {
			t.Error(err)
		}
	}

	err := f.fetcher.Refresh(f.ctx, f.id)

	all, _ := f.repository.OptionsByConnectors(f.ctx, []int64{f.id})
	if err != nil || len(all) != 0 {
		t.Fatalf("err %v, cached %+v", err, all)
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 每個同步週期先抓所有有來源的連接器的選項，沒有來源的連接器不呼叫
func Test_OptionsFetcher_RefreshAll_FetchesOnlyConnectorsWithASource(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	if _, err := f.repository.Add(f.ctx, connectorWith("Plain")); err != nil {
		t.Fatal(err)
	}
	f.remote.script("list_projects", projects(2), nil)

	f.fetcher.RefreshAll(f.ctx)

	if calls := f.remote.called(); len(calls) != 1 || len(f.cached(t, "param1").Options) != 2 {
		t.Fatalf("calls %+v", calls)
	}
}

// Feature: 參數選項抓取
//
//	Scenario: 同步迴圈每一輪都在同步前抓選項
func Test_Service_Loop_FetchesTheOptionsEachRound(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	f.remote.script("list_projects", projects(1), nil)
	refreshed := make(chan struct{}, 8)
	counting := countingRefresher{inner: f.fetcher, rounds: refreshed}
	deps := Dependencies{Connectors: f.repository, Settings: f.repository, Types: noTypes{}, Links: f.repository, Remote: f.remote, Publisher: noPublisher{}, Options: counting, Switch: alwaysOn{}}

	stop := NewService(deps, NewRunner()).Start(f.ctx, Options{Initial: 10 * time.Millisecond, Hour: 20 * time.Millisecond})
	defer stop()
	for range 2 {
		select {
		case <-refreshed:
		case <-time.After(10 * time.Second):
			t.Fatal("the loop did not fetch the options again")
		}
	}

	if len(f.cached(t, "param1").Options) != 1 {
		t.Fatalf("cached %+v", f.cached(t, "param1"))
	}
}

type alwaysOn struct{}

func (alwaysOn) Enabled(context.Context) (bool, error) { return true, nil }

type noTypes struct{}

func (noTypes) List(context.Context) ([]todo.Type, error) { return nil, nil }

type noPublisher struct{}

func (noPublisher) Publish(event.Topic) {}

type countingRefresher struct {
	inner  *OptionsFetcher
	rounds chan struct{}
}

func (refresher countingRefresher) RefreshAll(ctx context.Context) {
	refresher.inner.RefreshAll(ctx)
	select {
	case refresher.rounds <- struct{}{}:
	default:
	}
}

// Feature: 抓選項失敗的日誌
//
//	Scenario: 每次失敗寫一筆 WARN：連接器、參數、工具與錯誤；不含金鑰，也不含外部回傳的內容（todo-connector-params: Options fetch errors show where lists are）
//	  Given 連線失敗（錯誤帶 token）、工具回報錯誤（文字帶 token 與資料）、回傳找不到清單
//	  When 各抓一次選項
//	  Then 日誌各有一筆 WARN，帶 connector_id、param、tool；不含 token 與資料文字；找不到清單的那筆含路徑說明
//
// spectra-scenario: todo-connector-params / Error names the real list
func Test_OptionsFetcher_FailureIsLoggedWithoutTheTokenOrTheResult(t *testing.T) {
	f := newOptionsFixture(t, source("list_projects"))
	var logged strings.Builder
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	f.remote.script("list_projects", todosync.ToolResult{}, errors.New("401 for "+connectorToken))
	_ = f.fetcher.Refresh(f.ctx, f.id)
	f.remote.script("list_projects", todosync.ToolResult{IsError: true, Text: "denied " + connectorToken + " rows: 張三"}, nil)
	_ = f.fetcher.Refresh(f.ctx, f.id)
	f.remote.script("list_projects", todosync.ToolResult{Structured: map[string]any{"data": map[string]any{"items": []any{map[string]any{"name": "機密專案"}}}}}, nil)
	_ = f.fetcher.Refresh(f.ctx, f.id)

	text := logged.String()
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 3 {
		t.Fatalf("log lines %d:\n%s", len(lines), text)
	}
	for _, line := range lines {
		for _, want := range []string{"level=WARN", fmt.Sprintf("connector_id=%d", f.id), "param=param1", "tool=list_projects"} {
			if !strings.Contains(line, want) {
				t.Fatalf("%q lacks %q", line, want)
			}
		}
	}
	if strings.Contains(text, connectorToken) || strings.Contains(text, "張三") || strings.Contains(text, "機密專案") || !strings.Contains(lines[2], "data.items") {
		t.Fatalf("log:\n%s", text)
	}
}
