package todosync_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"
	service "telebrain/services/todosync"
)

var clock = time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)

// memoryStore is an in-memory ConnectorStore, SettingsStore, LinkStore and type list with the foreign keys of the
// real tables: a link or run of a todo or connector that is gone is todosync.ErrReferenceGone.
type memoryStore struct {
	mutex      sync.Mutex
	connectors map[int64]todosync.Connector
	settings   todosync.Settings
	types      []todo.Type
	todos      map[int64]todo.Todo
	links      map[todosync.LinkKey]todosync.Link
	runs       map[int64]todosync.Run
	// writes lists the link writes in order, e.g. "activate 1/2".
	writes []string
}

func newStore() *memoryStore {
	return &memoryStore{
		connectors: map[int64]todosync.Connector{}, todos: map[int64]todo.Todo{}, links: map[todosync.LinkKey]todosync.Link{},
		runs: map[int64]todosync.Run{}, settings: todosync.Settings{IntervalHours: 3},
	}
}

func (store *memoryStore) List(context.Context) ([]todosync.Connector, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	var listed []todosync.Connector
	for _, connector := range store.connectors {
		listed = append(listed, connector)
	}
	sort.Slice(listed, func(left, right int) bool { return listed[left].ID < listed[right].ID })
	return listed, nil
}

func (store *memoryStore) Get(_ context.Context, id int64) (todosync.Connector, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	connector, found := store.connectors[id]
	if !found {
		return todosync.Connector{}, todosync.ErrNotFound
	}
	return connector, nil
}

func (store *memoryStore) Add(_ context.Context, connector todosync.Connector) (int64, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	connector.ID = int64(len(store.connectors) + 1)
	store.connectors[connector.ID] = connector
	return connector.ID, nil
}

func (store *memoryStore) Replace(context.Context, int64, todosync.Connector) error { return nil }
func (store *memoryStore) Delete(context.Context, int64) error                      { return nil }

func (store *memoryStore) Settings(context.Context) (todosync.Settings, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.settings, nil
}

func (store *memoryStore) SaveSettings(_ context.Context, settings todosync.Settings) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.settings = settings
	return nil
}

func (store *memoryStore) Types(context.Context) ([]todo.Type, error) { return store.types, nil }

// typeList adapts the store to the engine's type list.
type typeList struct{ store *memoryStore }

func (list typeList) List(context.Context) ([]todo.Type, error) {
	list.store.mutex.Lock()
	defer list.store.mutex.Unlock()
	return append([]todo.Type(nil), list.store.types...), nil
}

func (store *memoryStore) Links(context.Context) (map[todosync.LinkKey]todosync.Link, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	copied := make(map[todosync.LinkKey]todosync.Link, len(store.links))
	for key, link := range store.links {
		copied[key] = link
	}
	return copied, nil
}

func (store *memoryStore) PendingTodos(context.Context) ([]todo.Todo, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	var listed []todo.Todo
	for _, row := range store.todos {
		listed = append(listed, row)
	}
	sort.Slice(listed, func(left, right int) bool { return listed[left].ID < listed[right].ID })
	return listed, nil
}

func (store *memoryStore) exists(todoID, connectorID int64) bool {
	_, hasTodo := store.todos[todoID]
	_, hasConnector := store.connectors[connectorID]
	return hasTodo && hasConnector
}

func (store *memoryStore) Hold(_ context.Context, todoID, connectorID int64, message string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if !store.exists(todoID, connectorID) {
		return todosync.ErrReferenceGone
	}
	key := todosync.LinkKey{TodoID: todoID, ConnectorID: connectorID}
	link := store.links[key]
	link.LastError = &message
	store.links[key] = link
	return nil
}

func (store *memoryStore) FailCreate(_ context.Context, todoID, connectorID int64, message string) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if !store.exists(todoID, connectorID) {
		return todosync.ErrReferenceGone
	}
	key := todosync.LinkKey{TodoID: todoID, ConnectorID: connectorID}
	link := store.links[key]
	link.Active, link.LastError = false, &message
	store.links[key] = link
	return nil
}

func (store *memoryStore) Activate(_ context.Context, todoID, connectorID int64, externalID, hash string, _ time.Time) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if !store.exists(todoID, connectorID) {
		return todosync.ErrReferenceGone
	}
	for key, link := range store.links {
		if key.TodoID == todoID && key.ConnectorID != connectorID && link.Active {
			link.Active = false
			store.links[key] = link
		}
	}
	store.links[todosync.LinkKey{TodoID: todoID, ConnectorID: connectorID}] = todosync.Link{ExternalID: &externalID, ArgsHash: hash, Active: true}
	return nil
}

func (store *memoryStore) RecordUpdate(_ context.Context, todoID, connectorID int64, externalID, hash string, _ time.Time) (bool, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	key := todosync.LinkKey{TodoID: todoID, ConnectorID: connectorID}
	link, found := store.links[key]
	if !found || !link.Active || link.ExternalID == nil || *link.ExternalID != externalID {
		return false, nil
	}
	link.ArgsHash, link.LastError = hash, nil
	store.links[key] = link
	return true, nil
}

func (store *memoryStore) FailUpdate(_ context.Context, todoID, connectorID int64, externalID, message string) (bool, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	key := todosync.LinkKey{TodoID: todoID, ConnectorID: connectorID}
	link, found := store.links[key]
	if !found || !link.Active || link.ExternalID == nil || *link.ExternalID != externalID {
		return false, nil
	}
	link.LastError = &message
	store.links[key] = link
	return true, nil
}

func (store *memoryStore) Deactivate(_ context.Context, todoID, connectorID int64) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	key := todosync.LinkKey{TodoID: todoID, ConnectorID: connectorID}
	if link, found := store.links[key]; found {
		link.Active = false
		store.links[key] = link
	}
	return nil
}

func (store *memoryStore) SaveRun(_ context.Context, run todosync.Run) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	if _, found := store.connectors[run.ConnectorID]; !found {
		return todosync.ErrReferenceGone
	}
	store.runs[run.ConnectorID] = run
	return nil
}

func (store *memoryStore) Runs(context.Context) (map[int64]todosync.Run, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.runs, nil
}

func (store *memoryStore) Pending(context.Context) (map[int64]int64, error) { return nil, nil }

func (store *memoryStore) HeldMessages(context.Context) (map[int64][]string, error) { return nil, nil }

func (store *memoryStore) link(todoID, connectorID int64) todosync.Link {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.links[todosync.LinkKey{TodoID: todoID, ConnectorID: connectorID}]
}

func (store *memoryStore) deleteTodo(todoID int64) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	delete(store.todos, todoID)
}

// call is one tool call the fake remote received.
type call struct {
	url, token, tool string
	arguments        map[string]any
}

// fakeRemote answers tool calls from handlers keyed by tool name; the default result is the id EXT-<n>.
type fakeRemote struct {
	mutex    sync.Mutex
	calls    []call
	handlers map[string]func(call) (todosync.ToolResult, error)
	// before runs at the start of every call, outside the lock.
	before func(call)
	count  int
}

func (remote *fakeRemote) ListTools(context.Context, string, string) ([]todosync.RemoteTool, error) {
	return nil, nil
}

func (remote *fakeRemote) CallTool(_ context.Context, url, token, name string, arguments map[string]any) (todosync.ToolResult, error) {
	made := call{url: url, token: token, tool: name, arguments: arguments}
	if remote.before != nil {
		remote.before(made)
	}
	remote.mutex.Lock()
	remote.calls = append(remote.calls, made)
	remote.count++
	number := remote.count
	handler := remote.handlers[name]
	remote.mutex.Unlock()
	if handler != nil {
		return handler(made)
	}
	return todosync.ToolResult{Text: `{"id":"EXT-` + string(rune('0'+number)) + `"}`}, nil
}

func (remote *fakeRemote) named(tool string) []call {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()
	var matching []call
	for _, made := range remote.calls {
		if made.tool == tool {
			matching = append(matching, made)
		}
	}
	return matching
}

func (remote *fakeRemote) total() int {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()
	return len(remote.calls)
}

type publisher struct {
	mutex  sync.Mutex
	topics []event.Topic
}

func (publish *publisher) Publish(topic event.Topic) {
	publish.mutex.Lock()
	defer publish.mutex.Unlock()
	publish.topics = append(publish.topics, topic)
}

type fixture struct {
	store     *memoryStore
	remote    *fakeRemote
	publisher *publisher
	deps      service.Dependencies
	engine    *service.Engine
}

func newFixture() *fixture {
	store, remote, publish := newStore(), &fakeRemote{handlers: map[string]func(call) (todosync.ToolResult, error){}}, &publisher{}
	deps := service.Dependencies{Connectors: store, Settings: store, Types: typeList{store}, Links: store, Remote: remote, Publisher: publish}
	return &fixture{store: store, remote: remote, publisher: publish, deps: deps, engine: service.NewEngine(deps, func() time.Time { return clock })}
}

func str(value string) *string { return &value }

func i64(value int64) *int64 { return &value }

// addConnector stores connector 1 (or the next id) with create_task/update_task and routes todos without a type to it.
func (f *fixture) addConnector(mutate func(*todosync.Connector)) int64 {
	open, doing, done := "未開始", "進行中", "已完成"
	connector := todosync.Connector{
		Name: "Notion", Enabled: true, URL: "http://notion.example/mcp", Token: "secret-abcd", CreateTool: "create_task", IDPath: "id",
		CreateArgs: map[string]any{"name": "{{title}}", "assignee": "{{param.assignee}}", "status": "{{status}}"},
		UpdateTool: str("update_task"), UpdateArgs: map[string]any{"task_id": "{{external_id}}", "status": "{{status}}", "assignee": "{{param.assignee}}"},
		Statuses: todosync.StatusMap{Open: &open, Doing: &doing, Done: &done},
		Params:   []todosync.Param{{Name: "assignee", Label: "指派人", Required: true}},
	}
	if mutate != nil {
		mutate(&connector)
	}
	id, _ := f.store.Add(context.Background(), connector)
	if f.store.settings.DefaultConnectorID == nil {
		f.store.settings.DefaultConnectorID = &id
	}
	return id
}

func (f *fixture) addTodo(id int64, title, status string, params string) {
	row := todo.Todo{ID: id, Title: title, Status: status}
	if params != "" {
		row.Params = &params
	}
	f.store.todos[id] = row
}

func (f *fixture) run(t *testing.T) {
	t.Helper()
	if err := f.engine.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// Feature: 同步引擎：建立
//
//	Scenario: 沒有連結的 open 待辦呼叫 create 工具一次，擷取外部編號並存成 active 連結，記下之後更新會送出的雜湊（go-todo-sync: Sync engine parity）
//	  Given 預設連接器（新增與更新工具、指派人必填）與帶參數的 open 待辦
//	  When 同步一輪
//	  Then create_task 收到 name、assignee、status（已對應為「未開始」）；連結 active、external_id=EXT-1、雜湊等於更新範本渲染後的雜湊；run 記成功 1 且發布 todo-sync
func Test_Engine_CreatesAnOpenTodoAndStoresTheLink(t *testing.T) {
	f := newFixture()
	connector := f.addConnector(nil)
	f.addTodo(1, "報價", todo.StatusOpen, `{"assignee":"wynne"}`)

	f.run(t)

	created := f.remote.named("create_task")
	link := f.store.link(1, connector)
	wantHash := todosync.ArgsHash(map[string]any{"task_id": "EXT-1", "status": "未開始", "assignee": "wynne"})
	if len(created) != 1 || created[0].arguments["name"] != "報價" || created[0].arguments["assignee"] != "wynne" || created[0].arguments["status"] != "未開始" ||
		created[0].url != "http://notion.example/mcp" || created[0].token != "secret-abcd" {
		t.Fatalf("calls %+v", f.remote.calls)
	}
	if !link.Active || link.ExternalID == nil || *link.ExternalID != "EXT-1" || link.ArgsHash != wantHash || link.LastError != nil {
		t.Fatalf("link %+v, want hash %s", link, wantHash)
	}
	run := f.store.runs[connector]
	if run.Successes != 1 || run.Failures != 0 || !run.StartedAt.Equal(clock) || len(f.publisher.topics) == 0 || f.publisher.topics[0] != event.TopicTodoSync {
		t.Fatalf("run %+v, topics %v", run, f.publisher.topics)
	}
}

// Feature: 同步引擎：更新
//
//	Scenario: 沒有變化不再呼叫；狀態變成 done 才呼叫 update 並帶外部編號；沒有更新工具的連接器不更新（go-todo-sync: Sync engine parity）
//	  Given 已建立連結的待辦
//	  When 再同步一輪、把待辦改成 done 再同步、再同步一輪
//	  Then 第二輪沒有任何呼叫；第三輪呼叫 update_task 帶 task_id=EXT-1、status=已完成，連結雜湊更新；第四輪沒有呼叫
func Test_Engine_UpdatesOnlyWhenTheHashChanges(t *testing.T) {
	f := newFixture()
	connector := f.addConnector(nil)
	f.addTodo(1, "報價", todo.StatusOpen, `{"assignee":"wynne"}`)
	f.run(t)

	f.run(t)
	afterIdle := f.remote.total()
	row := f.store.todos[1]
	row.Status = todo.StatusDone
	f.store.todos[1] = row
	f.run(t)
	updates := f.remote.named("update_task")
	f.run(t)

	if afterIdle != 1 || len(updates) != 1 || updates[0].arguments["task_id"] != "EXT-1" || updates[0].arguments["status"] != "已完成" || f.remote.total() != 2 {
		t.Fatalf("idle calls %d, updates %+v, total %d", afterIdle, updates, f.remote.total())
	}
	want := todosync.ArgsHash(map[string]any{"task_id": "EXT-1", "status": "已完成", "assignee": "wynne"})
	if link := f.store.link(1, connector); link.ArgsHash != want || !link.Active {
		t.Fatalf("link %+v, want hash %s", link, want)
	}
	if run := f.store.runs[connector]; run.Successes != 0 || run.Failures != 0 {
		t.Fatalf("the idle run recorded %+v", run)
	}
}

// Feature: 同步引擎：缺少參數
//
//	Scenario: 必填參數空白時不呼叫外部工具，連結記「缺少參數：指派人」，補上後下一輪推送並清除錯誤（go-todo-sync: Sync engine parity）
//	  Given 指派人必填、沒有預設值的連接器與沒有 params 的待辦，另一個待辦有值
//	  When 同步一輪、補上第一個待辦的 params 後再同步一輪
//	  Then 第一輪只有有值的那筆呼叫 create；缺參數的連結 inactive 且帶訊息；第二輪第一個待辦被建立、連結 active 且沒有錯誤
func Test_Engine_HoldsATodoThatLacksARequiredParameter(t *testing.T) {
	f := newFixture()
	connector := f.addConnector(nil)
	f.addTodo(1, "缺指派人", todo.StatusOpen, "")
	f.addTodo(2, "有指派人", todo.StatusOpen, `{"assignee":"amy"}`)

	f.run(t)
	held := f.store.link(1, connector)
	callsAfterFirst := f.remote.total()
	row := f.store.todos[1]
	row.Params = str(`{"assignee":"wynne"}`)
	f.store.todos[1] = row
	f.run(t)

	released := f.store.link(1, connector)
	if callsAfterFirst != 1 || f.remote.named("create_task")[0].arguments["name"] != "有指派人" || held.Active || held.LastError == nil || *held.LastError != "缺少參數：指派人" {
		t.Fatalf("first run: calls %d, held link %+v", callsAfterFirst, held)
	}
	if !released.Active || released.LastError != nil || len(f.remote.named("create_task")) != 2 {
		t.Fatalf("second run: link %+v, calls %+v", released, f.remote.calls)
	}
}

// Feature: 同步引擎：不建立的情況
//
//	Scenario: done 或 cancelled 且沒有連結的待辦、狀態對應為 null 的待辦、沒有目標連接器的待辦、停用的連接器都不呼叫（go-todo-sync: Sync engine parity）
//	  Given 預設連接器的 cancelled 對應 null；done 沒連結、cancelled 沒連結的待辦；綁到沒有連接器類型的待辦；停用連接器的待辦
//	  When 同步一輪
//	  Then 沒有任何外部呼叫，也沒有連結
func Test_Engine_SkipsTodosThatNeedNoPush(t *testing.T) {
	f := newFixture()
	f.addConnector(nil)
	disabled := f.addConnector(func(connector *todosync.Connector) { connector.Name, connector.Enabled = "Off", false })
	f.store.types = []todo.Type{{ID: 1, Name: "無"}, {ID: 2, Name: "停用", ConnectorID: &disabled}}
	f.addTodo(1, "完成", todo.StatusDone, `{"assignee":"a"}`)
	f.addTodo(2, "取消", todo.StatusCancelled, `{"assignee":"a"}`)
	row := todo.Todo{ID: 3, Title: "無連接器", Status: todo.StatusOpen, TypeID: i64(1)}
	f.store.todos[3] = row
	row = todo.Todo{ID: 4, Title: "停用", Status: todo.StatusOpen, TypeID: i64(2)}
	f.store.todos[4] = row

	f.run(t)

	if f.remote.total() != 0 || len(f.store.links) != 0 {
		t.Fatalf("calls %+v, links %v", f.remote.calls, f.store.links)
	}
}

// Feature: 同步引擎：換連接器
//
//	Scenario: 類型改綁到另一個連接器時，舊連結停用且不呼叫舊連接器，新連接器建立新連結（go-todo-sync: Sync engine parity）
//	  Given 待辦已 active 連結到連接器 A，之後類型改綁到連接器 B
//	  When 同步一輪
//	  Then A 的連結 inactive 且 A 沒有新的呼叫；B 的 create 被呼叫、連結 active
func Test_Engine_MovesATodoToTheNewConnector(t *testing.T) {
	f := newFixture()
	first := f.addConnector(nil)
	second := f.addConnector(func(connector *todosync.Connector) {
		connector.Name, connector.URL = "Other", "http://other.example/mcp"
	})
	f.store.types = []todo.Type{{ID: 1, Name: "工作", ConnectorID: &first}}
	f.store.todos[1] = todo.Todo{ID: 1, Title: "報價", Status: todo.StatusOpen, TypeID: i64(1), Params: str(`{"assignee":"a"}`)}
	f.run(t)
	callsToFirst := f.remote.total()
	f.store.types = []todo.Type{{ID: 1, Name: "工作", ConnectorID: &second}}

	f.run(t)

	if callsToFirst != 1 || f.remote.total() != 2 || f.remote.calls[1].url != "http://other.example/mcp" || f.store.link(1, first).Active || !f.store.link(1, second).Active {
		t.Fatalf("calls %+v, links %+v", f.remote.calls, f.store.links)
	}
}

// Feature: 同步引擎：失敗與重試
//
//	Scenario: 呼叫失敗只記在連結上、不含 token、最多 500 字，其他待辦照常；下一輪成功就變 active（go-todo-sync: Sync writes are safe under concurrency）
//	  Given create_task 對第一個待辦回含 token 的很長錯誤，對第二個正常
//	  When 同步一輪，再同步一輪（這次成功）
//	  Then 第一輪第二個待辦已建立；第一個待辦的連結 inactive、錯誤不含 secret-abcd 且 500 字；run 記失敗 1、成功 1；第二輪第一個待辦成功
func Test_Engine_RecordsFailuresWithoutTheTokenAndRetries(t *testing.T) {
	f := newFixture()
	connector := f.addConnector(nil)
	f.addTodo(1, "壞的", todo.StatusOpen, `{"assignee":"a"}`)
	f.addTodo(2, "好的", todo.StatusOpen, `{"assignee":"a"}`)
	failing := true
	f.remote.handlers["create_task"] = func(made call) (todosync.ToolResult, error) {
		if made.arguments["name"] == "壞的" && failing {
			return todosync.ToolResult{}, errors.New("rejected with Bearer secret-abcd " + strings.Repeat("長", 700))
		}
		return todosync.ToolResult{Text: `{"id":"EXT-` + made.arguments["name"].(string) + `"}`}, nil
	}

	f.run(t)
	failed := f.store.link(1, connector)
	run := f.store.runs[connector]
	failing = false
	f.run(t)

	if failed.Active || failed.LastError == nil || strings.Contains(*failed.LastError, "secret-abcd") || !strings.Contains(*failed.LastError, "••••") || len([]rune(*failed.LastError)) != 500 ||
		!f.store.link(2, connector).Active || run.Failures != 1 || run.Successes != 1 || run.LastError == nil || strings.Contains(*run.LastError, "secret-abcd") {
		t.Fatalf("failed link %+v, run %+v", failed, run)
	}
	if retried := f.store.link(1, connector); !retried.Active || retried.LastError != nil {
		t.Fatalf("after retry %+v", retried)
	}
}

// Feature: 同步引擎：外部編號
//
//	Scenario: 結果不是 JSON、路徑讀不到、工具回報錯誤（有文字與沒有文字）都算失敗並留下訊息（go-todo-sync: Sync engine parity）
//	  Given create_task 依序回「已建立任務」、{"other":1}、isError 附文字、isError 沒有文字
//	  When 各同步一輪
//	  Then 連結的錯誤依序是「無法讀取外部編號」、「無法讀取外部編號」、工具的文字、「外部工具回報失敗」，且都沒有 active 連結
func Test_Engine_FailsWhenTheExternalIDCannotBeRead(t *testing.T) {
	results := []todosync.ToolResult{
		{Text: "已建立任務"}, {Text: `{"other":1}`}, {Text: "權限不足", IsError: true}, {IsError: true},
	}
	want := []string{"無法讀取外部編號", "無法讀取外部編號", "權限不足", "外部工具回報失敗"}
	for index, result := range results {
		f := newFixture()
		connector := f.addConnector(nil)
		f.addTodo(1, "報價", todo.StatusOpen, `{"assignee":"a"}`)
		f.remote.handlers["create_task"] = func(call) (todosync.ToolResult, error) { return result, nil }

		f.run(t)

		link := f.store.link(1, connector)
		if link.Active || link.LastError == nil || *link.LastError != want[index] {
			t.Errorf("result %d: link %+v", index, link)
		}
	}
}

// Feature: 同步引擎：推送期間待辦被刪
//
//	Scenario: 外部建立成功但待辦在呼叫期間被刪，寫連結的外鍵失敗只記警告，其餘待辦照常（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 兩個待辦；第一個待辦的 create 呼叫進行中被刪掉
//	  When 同步一輪
//	  Then 這一輪沒有錯誤；第二個待辦被建立；第一個待辦沒有連結；log 有一則 warn
func Test_Engine_TodoDeletedDuringAPush_OnlyWarns(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	f := newFixture()
	connector := f.addConnector(nil)
	f.addTodo(1, "會被刪", todo.StatusOpen, `{"assignee":"a"}`)
	f.addTodo(2, "照常", todo.StatusOpen, `{"assignee":"a"}`)
	f.remote.before = func(made call) {
		if made.arguments["name"] == "會被刪" {
			f.store.deleteTodo(1)
		}
	}

	err := f.engine.RunOnce(t.Context())

	if err != nil || len(f.remote.named("create_task")) != 2 || len(f.store.links) != 1 || !f.store.link(2, connector).Active || !strings.Contains(logs.String(), "deleted") {
		t.Fatalf("err %v, calls %d, links %v, logs %q", err, len(f.remote.named("create_task")), f.store.links, logs.String())
	}
}

// Feature: 同步引擎：連結在更新期間被換掉
//
//	Scenario: 更新寫回以 external_id 為條件，條件不符時不寫入也不中止（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 已建立連結的待辦，狀態改 done；update 呼叫進行中連結被換成另一個 external_id
//	  When 同步一輪
//	  Then 這一輪沒有錯誤；連結的雜湊維持新連結的值
func Test_Engine_UpdateWriteBackIsConditional(t *testing.T) {
	f := newFixture()
	connector := f.addConnector(nil)
	f.addTodo(1, "報價", todo.StatusOpen, `{"assignee":"a"}`)
	f.run(t)
	row := f.store.todos[1]
	row.Status = todo.StatusDone
	f.store.todos[1] = row
	f.remote.before = func(made call) {
		if made.tool == "update_task" {
			f.store.links[todosync.LinkKey{TodoID: 1, ConnectorID: connector}] = todosync.Link{ExternalID: str("EXT-NEW"), ArgsHash: "replaced", Active: true}
		}
	}

	err := f.engine.RunOnce(t.Context())

	if link := f.store.link(1, connector); err != nil || link.ArgsHash != "replaced" || *link.ExternalID != "EXT-NEW" {
		t.Fatalf("err %v, link %+v", err, link)
	}
}

// Feature: 同步引擎：一次只跑一輪
//
//	Scenario: 進行中時手動觸發被拒絕，只有一輪推送每個待辦；沒有服務時回未啟動（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 已啟動的服務，create 呼叫卡住的一輪進行中
//	  When 再觸發兩次
//	  Then 兩次都是 ErrBusy、IsRunning 為真；放行後 create 只呼叫一次；結束後可再觸發；沒有服務的 Runner 回 ErrNotReady
func Test_Runner_RejectsATriggerWhileARunIsInProgress(t *testing.T) {
	f := newFixture()
	f.addConnector(nil)
	f.addTodo(1, "報價", todo.StatusOpen, `{"assignee":"a"}`)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	f.remote.before = func(call) {
		entered <- struct{}{}
		<-release
	}
	runner := service.NewRunner()
	notReady := runner.Trigger()
	stop := service.NewService(f.deps, runner).Start(t.Context(), service.Options{Initial: time.Hour, Now: func() time.Time { return clock }})
	defer stop()

	first := runner.Trigger()
	<-entered
	second, third := runner.Trigger(), runner.Trigger()
	running := runner.IsRunning()
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for runner.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	again := runner.Trigger()
	for runner.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	if !errors.Is(notReady, service.ErrNotReady) || first != nil || !errors.Is(second, service.ErrBusy) || !errors.Is(third, service.ErrBusy) || !running || again != nil {
		t.Fatalf("not ready %v, first %v, busy %v %v, running %v, again %v", notReady, first, second, third, running, again)
	}
	if len(f.remote.named("create_task")) != 1 {
		t.Fatalf("create calls = %d", len(f.remote.named("create_task")))
	}
}

// Feature: 同步迴圈
//
//	Scenario: 首輪等 Initial 之後才跑，之後每次等完重讀間隔，停止後不再跑（go-todo-sync: Sync engine parity）
//	  Given Initial 100 毫秒、每小時 20 毫秒、間隔 1 小時的服務
//	  When 啟動、在 Initial 之前檢查、等到至少兩輪、把間隔改成 24 小時、停止
//	  Then Initial 之前沒有跑；有至少兩輪（run 的時間戳記次數增加）；改成 24 小時後最多再多一輪；停止後輪數不變
func Test_Service_LoopWaitsForTheInitialDelayAndRereadsTheInterval(t *testing.T) {
	f := newFixture()
	connector := f.addConnector(nil)
	f.store.settings.IntervalHours = 1
	f.deps.Switch = newSwitch(true, nil)
	var rounds int
	var mutex sync.Mutex
	f.deps.Publisher = countingPublisher{on: func() { mutex.Lock(); rounds++; mutex.Unlock() }}
	count := func() int { mutex.Lock(); defer mutex.Unlock(); return rounds }
	runner := service.NewRunner()
	stop := service.NewService(f.deps, runner).Start(t.Context(), service.Options{Initial: 100 * time.Millisecond, Hour: 20 * time.Millisecond, Now: func() time.Time { return clock }})

	early := count()
	deadline := time.Now().Add(5 * time.Second)
	for count() < 4 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	reached := count()
	_ = f.store.SaveSettings(t.Context(), todosync.Settings{IntervalHours: 24, DefaultConnectorID: &connector})
	time.Sleep(60 * time.Millisecond)
	slowed := count()
	time.Sleep(120 * time.Millisecond)
	stable := count()
	stop()
	stopped := count()
	time.Sleep(60 * time.Millisecond)

	if early != 0 || reached < 4 || stable > slowed+2 || count() != stopped || stopped < reached {
		t.Fatalf("early %d, reached %d, slowed %d, stable %d, stopped %d, final %d", early, reached, slowed, stable, stopped, count())
	}
}

type countingPublisher struct{ on func() }

func (publish countingPublisher) Publish(event.Topic) { publish.on() }
