package mcp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	memoryquery "telebrain/application/memory/query"
	todocommand "telebrain/application/todo/command"
	todoquery "telebrain/application/todo/query"
	"telebrain/application/todo/unit_test/fake"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	"telebrain/domain/mcpclient"
	"telebrain/domain/memory"
	"telebrain/domain/todo"

	"pkg/rdbms"

	"gorm.io/gorm"
)

// postExternal posts body to the external handler as the gateway does: with the authenticated client on the context.
func postExternal(t *testing.T, handler http.Handler, client mcpclient.Client, body string) string {
	t.Helper()
	request := httptest.NewRequestWithContext(WithExternalClient(context.Background(), client), http.MethodPost, "/mcp", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	response := recorder.Result()
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return string(content)
}

func newExternalFixture(t *testing.T) (http.Handler, *todoFixtureTools) {
	t.Helper()
	memories, repository, _ := newMemoryTools()
	for _, stored := range []memory.Memory{
		{Title: "shared", Content: "shared 內容", Tag: "共享"},
		{Title: "other-tag", Content: "other-tag 內容", Tag: "私人"},
		{Title: "habit", Content: "habit 內容", Tag: memory.TagHabit},
		{Title: "expired", Content: "expired 內容", Tag: "共享", ExpiresAt: "2020-01-01"},
		{Title: "chat-scoped", Content: "chat-scoped 內容", Tag: "共享", Scope: memoryScope("-300", "")},
	} {
		if _, err := repository.Insert(context.Background(), stored, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	todos := newToolsFixture(t, todo.ConnectorCatalog{})
	return NewExternalHandler(todos.tools, memories, NewGeneralTools(nil, nil, nil, time.Now), nil, "", time.Now), &todoFixtureTools{todos.tools}
}

type todoFixtureTools struct{ tools *TodoTools }

// Feature: 外部 client 的工具白名單
//
//	Scenario: 拿到的工具是儲存的名稱與上限的交集；沒有儲存任何工具就沒有工具（external-mcp-gateway: Each client sees only its whitelisted tools）
//	  Given 儲存了上限內外名稱的 client、沒有工具的 client
//	  When tools/list 與呼叫上限外的工具
//	  Then 只列上限內且有儲存的；上限外的呼叫回錯誤
//
// spectra-scenario: external-mcp-gateway / Stored names outside the cap are not offered
func Test_External_OffersTheStoredToolsWithinTheCap(t *testing.T) {
	handler, _ := newExternalFixture(t)
	client := mcpclient.Client{ID: 1, Name: "claude", Tools: []string{"memory_list", "send_message"}}

	offered := toolNames(t, postExternal(t, handler, client, listRequest))
	everything := toolNames(t, postExternal(t, handler, mcpclient.Client{ID: 2, Tools: ToolNames()}, listRequest))
	none := toolNames(t, postExternal(t, handler, mcpclient.Client{ID: 3}, listRequest))
	called := postExternal(t, handler, client, callRequest("send_message", `{"chat_id":"1","text":"x"}`))

	want := []string{"datetime_now", "memory_get", "memory_list", "memory_search", "mytodo_add", "mytodo_completed", "mytodo_get", "mytodo_list"}
	cap := slices.Clone(ExternalTools())
	slices.Sort(cap)
	if !slices.Equal(offered, []string{"memory_list"}) || !slices.Equal(cap, want) || len(none) != 0 || !strings.Contains(called, `"error"`) {
		t.Fatalf("offered %v, cap %v, none %v, send_message %s", offered, cap, none, called)
	}
	for _, name := range everything {
		if !slices.Contains(want, name) {
			t.Fatalf("offered %s", name)
		}
	}
}

// Feature: 外部 client 的記憶範圍
//
//	Scenario: 只讀得到 client 標籤的全域、未過期、非習慣記憶；沒有標籤就讀不到（external-mcp-gateway: Each client sees only its whitelisted tools）
//	  Given 標籤各異、有範圍與過期的記憶
//	  When 有「共享」標籤（另含「習慣」）與沒有標籤的 client 列出、搜尋、讀取
//	  Then 前者只看到全域的共享記憶；後者回沒有記憶
//
// spectra-scenario: external-mcp-gateway / Memory scope of a client
// spectra-scenario: external-mcp-gateway / No tags reads nothing
func Test_External_ReadsOnlyTheMemoriesOfTheClientTags(t *testing.T) {
	handler, _ := newExternalFixture(t)
	tools := []string{"memory_list", "memory_get", "memory_search"}
	client := mcpclient.Client{ID: 1, Tools: tools, Tags: []string{"共享", memory.TagHabit}}

	listed := postExternal(t, handler, client, callRequest("memory_list", `{"chat_id":"-300"}`))
	found := postExternal(t, handler, client, callRequest("memory_search", `{"keyword":"內容","chat_id":"-300"}`))
	read := postExternal(t, handler, client, callRequest("memory_get", `{"ids":[1,2,3,4,5]}`))
	untagged := postExternal(t, handler, mcpclient.Client{ID: 2, Tools: tools}, callRequest("memory_list", `{}`))

	for _, hidden := range []string{"other-tag", "habit", "expired", "chat-scoped"} {
		if strings.Contains(listed+found+read, hidden) {
			t.Fatalf("%s is visible: %s %s %s", hidden, listed, found, read)
		}
	}
	if !strings.Contains(listed, "shared") || !strings.Contains(found, "shared") || !strings.Contains(read, "shared 內容") || !strings.Contains(untagged, "目前沒有長期記憶") {
		t.Fatalf("listed %s found %s read %s untagged %s", listed, found, read, untagged)
	}
}

// Feature: 外部呼叫失敗
//
//	Scenario: 工具回「錯誤：」時外部入口標 isError，主 MCP 同一個失敗維持不標（external-mcp-gateway: External tool failures are marked as errors）
//	  Given 不存在的待辦編號
//	  When 外部 client 與大腦各呼叫 mytodo_get
//	  Then 外部結果 isError 為 true；大腦的沒有 isError；成功的外部呼叫也沒有
//
// spectra-scenario: external-mcp-gateway / Failed external call is an error result
func Test_External_MarksFailedToolResultsAsErrors(t *testing.T) {
	handler, fixture := newExternalFixture(t)
	client := mcpclient.Client{ID: 1, Tools: []string{"mytodo_get", "mytodo_list"}}
	main := NewHandler(fixture.tools, nil, nil, nil, nil, nil, nil, nil)

	failed := postExternal(t, handler, client, callRequest("mytodo_get", `{"todo_id":999}`))
	listed := postExternal(t, handler, client, callRequest("mytodo_list", `{}`))
	mistyped := postExternal(t, handler, client, callRequest("mytodo_get", `{"todo_id":true}`))
	brain := postAs(t, main, "", callRequest("mytodo_get", `{"todo_id":999}`))

	if !strings.Contains(failed, `"isError":true`) || !strings.Contains(failed, "錯誤：") || !strings.Contains(mistyped, `"isError":true`) {
		t.Fatalf("external failed %s, mistyped %s", failed, mistyped)
	}
	if strings.Contains(listed, `"isError":true`) || strings.Contains(brain, `"isError":true`) || !strings.Contains(brain, "錯誤：") {
		t.Fatalf("listed %s, brain %s", listed, brain)
	}
}

// Feature: 外部 client 新增待辦
//
//	Scenario: 只收標題、內文、期限與 key，重送不重複建立，換內容重用 key 回錯誤；其他欄位一律不寫入（external-mcp-gateway: External mytodo_add is narrow and idempotent）
//	  Given 暫存資料庫上的待辦工具與一個 client
//	  When 同 key 送兩次、換標題再用同 key、帶 type／chat_id／params／start_at／advice_id 新增、缺 key 或空白標題
//	  Then 同 key 只有一筆且兩次回同一編號；換內容是錯誤結果；多出的欄位沒有寫入且來源是 external_mcp 與 client；缺 key 與空白標題是錯誤
//
// spectra-scenario: external-mcp-gateway / Same key twice creates one todo
// spectra-scenario: external-mcp-gateway / Same key with different content is refused
// spectra-scenario: external-mcp-gateway / Extra arguments are dropped
func Test_External_TodoAddIsNarrowAndIdempotent(t *testing.T) {
	handler, todos, client := newExternalDatabaseFixture(t)
	add := func(arguments string) string {
		return postExternal(t, handler, client, callRequest("mytodo_add", arguments))
	}

	first := add(`{"title":"買牛奶","idempotency_key":"k1"}`)
	second := add(`{"title":" 買牛奶 ","idempotency_key":"k1"}`)
	reused := add(`{"title":"買麵包","idempotency_key":"k1"}`)
	extra := add(`{"title":"帶多餘欄位","content":"內文","due_at":"2026-12-20","idempotency_key":"k2","type":"工作","chat_id":"-100","thread_id":"3","params":{"a":"b"},"start_at":"2026-12-13","advice_id":1}`)
	unkeyed := add(`{"title":"沒有 key"}`)
	long := add(`{"title":"x","idempotency_key":"` + strings.Repeat("k", 129) + `"}`)
	blank := add(`{"title":"  ","idempotency_key":"k3"}`)

	stored, err := todos.ListByStatus(context.Background(), "", 50)
	if err != nil || len(stored) != 2 {
		t.Fatalf("todos %+v, err %v", stored, err)
	}
	if !strings.Contains(first, "T-1") || !strings.Contains(second, "T-1") || strings.Contains(second, `"isError":true`) {
		t.Fatalf("first %s second %s", first, second)
	}
	for name, answer := range map[string]string{"reused": reused, "unkeyed": unkeyed, "long key": long, "blank title": blank} {
		if !strings.Contains(answer, `"isError":true`) {
			t.Errorf("%s: %s", name, answer)
		}
	}
	added := stored[slices.IndexFunc(stored, func(one todo.Todo) bool { return one.Title == "帶多餘欄位" })]
	if strings.Contains(extra, `"isError":true`) || added.Content != "內文" || added.DueAt == nil || added.TypeID != nil || added.StartAt != nil || added.Params != nil ||
		added.SourceType == nil || *added.SourceType != "external_mcp" || added.Source == nil || *added.Source != `{"client_id":1}` {
		t.Fatalf("extra %s, stored %+v", extra, added)
	}
}

// newExternalAuditFixture is newExternalDatabaseFixture with the database it serves.
func newExternalAuditFixture(t *testing.T) (http.Handler, mcpclient.Client, *gorm.DB) {
	t.Helper()
	handler, _, client, db := newExternalStack(t)
	return handler, client, db
}

// newExternalDatabaseFixture serves the external tools over a temporary database with one client that may add todos.
func newExternalDatabaseFixture(t *testing.T) (http.Handler, *repository.TodoRepository, mcpclient.Client) {
	t.Helper()
	handler, todos, client, _ := newExternalStack(t)
	return handler, todos, client
}

func newExternalStack(t *testing.T) (http.Handler, *repository.TodoRepository, mcpclient.Client, *gorm.DB) {
	t.Helper()
	ctx := context.Background()
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "external.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	clock := func() time.Time { return fixedNow }
	todos, clients := repository.NewTodoRepository(db), repository.NewMCPClientRepository(db)
	id, err := clients.Add(ctx, mcpclient.NewClient{Name: "claude", TokenSHA256: strings.Repeat("a", 64), CreatedAt: fixedNow})
	if err != nil {
		t.Fatal(err)
	}
	tools := NewTodoTools(todocommand.NewCreateTodo(todos, &fake.Publisher{}, clock), nil, nil, todoquery.NewGetTodo(todos),
		todoquery.NewListTodosByStatus(todos), todoquery.NewListCompletedTodos(todos), nil, &syncFeature{}, &linkedAdvice{of: map[int64][]int64{}}, clients)
	memories := repository.NewMemoryRepository(db)
	memoryTools := NewMemoryTools(nil, nil, nil, memoryquery.NewListVisibleMemories(memories), memoryquery.NewListActiveMemories(memories, clock), nil, clock)
	return NewExternalHandler(tools, memoryTools, nil, clients, "", clock), todos, mcpclient.Client{ID: id, Name: "claude", Tools: []string{"mytodo_add", "mytodo_get", "mytodo_list"}}, db
}
