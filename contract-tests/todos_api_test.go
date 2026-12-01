package contracttests

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"telebrain/contract-tests/harness"
)

// findActiveTodo returns the todo with id from GET /api/todos, or nil.
func findActiveTodo(ctx context.Context, t *testing.T, inst *harness.Instance, id float64) map[string]any {
	t.Helper()
	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil).DecodeObject(t)
	for _, element := range readList(t, body, "todos") {
		if todo, isObject := element.(map[string]any); isObject && todo["id"] == id {
			return todo
		}
	}
	return nil
}

// createTodo posts a todo and returns its id.
func createTodo(ctx context.Context, t *testing.T, inst *harness.Instance, fields map[string]any) float64 {
	t.Helper()
	created := inst.Console.Expect(ctx, t, http.StatusCreated, http.MethodPost, "/api/todos", fields).DecodeObject(t)
	if created["ok"] != true {
		t.Fatalf("create: %v", created)
	}
	return readNumber(t, created, "id")
}

// Feature: 控制台待辦 API
//
//	Scenario: 新增、列出、更新待辦
//	  Given 運作中的實例
//	  When POST /api/todos 帶前後有空白的標題與期限，再 PATCH 標題、清除期限、改為 doing
//	  Then GET /api/todos 回傳去空白的標題、解析後的期限、source manual，並反映每次更新
//
//	對應 openspec daily-planning: Todo list API、Todo write API；
//	todo-record: Todo title and body
func Test_ConsoleTodos_CreateListUpdate_Roundtrip(t *testing.T) {
	verifies(t, "daily-planning", "Todo list API")
	verifies(t, "daily-planning", "Todo write API")
	verifies(t, "todo-record", "Todo title and body")
	ctx, inst := startInstance(t)

	todoID := createTodo(ctx, t, inst, map[string]any{"title": "  買牛奶  ", "due_at": "2026-12-01 09:00"})

	created := findActiveTodo(ctx, t, inst, todoID)
	if created == nil {
		t.Fatal("created todo is missing from GET /api/todos")
	}
	wantFields := map[string]any{
		"title": "買牛奶", "status": "open", "due_date": "2026-12-01", "due_time": "09:00", "source_type": "manual",
	}
	for field, want := range wantFields {
		if created[field] != want {
			t.Fatalf("todo %s = %v, want %v (todo %v)", field, created[field], want, created)
		}
	}

	path := "/api/todos/" + formatTodoID(todoID)
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, path, map[string]any{"title": "買鮮奶", "due_at": nil})
	renamed := findActiveTodo(ctx, t, inst, todoID)
	if renamed["title"] != "買鮮奶" || renamed["due_at"] != nil {
		t.Fatalf("after update: %v", renamed)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, path, map[string]any{"status": "doing"})
	if started := findActiveTodo(ctx, t, inst, todoID); started["status"] != "doing" {
		t.Fatalf("after start: %v", started)
	}
}

// Feature: 控制台待辦 API
//
//	Scenario: 拒絕不合法的寫入
//	  Given 一筆既有待辦
//	  When 送出空白標題、不存在的待辦、不合法的狀態或空白的新標題
//	  Then 依序回 400、404、400、400
//
//	對應 openspec daily-planning: Todo write API；todo-record: Todo title and body
func Test_ConsoleTodos_RejectInvalidWrites_Table(t *testing.T) {
	verifies(t, "daily-planning", "Todo write API")
	verifies(t, "todo-record", "Todo title and body")
	ctx, inst := startInstance(t)
	existingPath := "/api/todos/" + formatTodoID(createTodo(ctx, t, inst, map[string]any{"title": "有效"}))

	tests := []struct {
		name       string
		method     string
		path       string
		body       map[string]any
		wantStatus int
	}{
		{name: "blank title on create", method: http.MethodPost, path: "/api/todos", body: map[string]any{"title": "   "}, wantStatus: http.StatusBadRequest},
		{name: "unknown todo on update", method: http.MethodPatch, path: "/api/todos/987654", body: map[string]any{"title": "x"}, wantStatus: http.StatusNotFound},
		{name: "invalid status", method: http.MethodPatch, path: existingPath, body: map[string]any{"status": "bogus"}, wantStatus: http.StatusBadRequest},
		{name: "blank title on update", method: http.MethodPatch, path: existingPath, body: map[string]any{"title": ""}, wantStatus: http.StatusBadRequest},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			inst.Console.Expect(ctx, t, testCase.wantStatus, testCase.method, testCase.path, testCase.body)
		})
	}
}

// Feature: 控制台待辦完成
//
//	Scenario: 完成後移到已完成清單，重開後清除完成時間
//	  Given 一筆 open 的待辦
//	  When PATCH status done，查已完成清單，再 PATCH status open
//	  Then 活動清單不再含它、已完成清單含它並有 completed_at；重開後 completed_at 為空
//
//	對應 openspec todo-record: Todo completion time；daily-planning: Completed todo API
func Test_ConsoleTodos_Complete_MovesToCompletedList(t *testing.T) {
	verifies(t, "todo-record", "Todo completion time")
	verifies(t, "daily-planning", "Completed todo API")
	ctx, inst := startInstance(t)
	todoID := createTodo(ctx, t, inst, map[string]any{"title": "寫報告"})
	path := "/api/todos/" + formatTodoID(todoID)

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, path, map[string]any{"status": "done"})

	if active := findActiveTodo(ctx, t, inst, todoID); active != nil {
		t.Fatalf("done todo is still in the active list: %v", active)
	}
	today := readString(t, inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil).DecodeObject(t), "today")
	completedBody := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/todos/completed?from="+today+"&to="+today, nil).DecodeObject(t)
	var completed map[string]any
	for _, element := range readList(t, completedBody, "todos") {
		if todo, isObject := element.(map[string]any); isObject && todo["id"] == todoID {
			completed = todo
		}
	}
	if completed == nil {
		t.Fatalf("completed todo missing from /api/todos/completed: %v", completedBody)
	}
	if completed["status"] != "done" || completed["completed_at"] == nil {
		t.Fatalf("completed todo: %v", completed)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, path, map[string]any{"status": "open"})
	reopened := findActiveTodo(ctx, t, inst, todoID)
	if reopened == nil || reopened["completed_at"] != nil {
		t.Fatalf("reopened todo keeps completed_at: %v", reopened)
	}
}

// Feature: 控制台單筆待辦 API
//
//	Scenario: 已完成待辦的單筆查詢帶開始、狀態與完成時間，欄位與清單相同；不存在的 id 回 404
//	  Given 一筆有開始與期限、已改為 done 的待辦
//	  When GET /api/todos/{id}，再 GET /api/todos/987654
//	  Then 前者帶開始日期與時間、done、completed_at，欄位與已完成清單的同一筆相同；後者 404 找不到待辦
//
//	對應 openspec daily-planning: Todo detail API
func Test_ConsoleTodos_Detail_ReturnsADoneTodoWithItsStart(t *testing.T) {
	verifies(t, "daily-planning", "Todo detail API")
	ctx, inst := startInstance(t)
	todoID := createTodo(ctx, t, inst, map[string]any{"title": "寫報告", "start_at": "2026-11-05 09:30", "due_at": "2026-12-01"})
	path := "/api/todos/" + formatTodoID(todoID)
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, path, map[string]any{"status": "done"})

	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, path, nil).DecodeObject(t)
	missing := inst.Console.Expect(ctx, t, http.StatusNotFound, http.MethodGet, "/api/todos/987654", nil).DecodeObject(t)

	detail := readObject(t, body, "todo")
	want := map[string]any{"id": todoID, "title": "寫報告", "status": "done", "start_date": "2026-11-05", "start_time": "09:30", "due_date": "2026-12-01", "source_type": "manual"}
	for field, value := range want {
		if detail[field] != value {
			t.Fatalf("todo %s = %v, want %v (body %v)", field, detail[field], value, body)
		}
	}
	if body["ok"] != true || detail["completed_at"] == nil || missing["error"] != "找不到待辦" {
		t.Fatalf("body %v, missing %v", body, missing)
	}
	today := readString(t, inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil).DecodeObject(t), "today")
	completed := readList(t, inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos/completed?from="+today+"&to="+today, nil).DecodeObject(t), "todos")
	if len(completed) != 1 {
		t.Fatalf("completed list: %v", completed)
	}
	listed := completed[0].(map[string]any)
	delete(listed, "completed_date")
	delete(listed, "completed_time")
	if !reflect.DeepEqual(listed, detail) {
		t.Fatalf("list %v\ndetail %v", listed, detail)
	}
}

// Feature: 控制台待辦 API
//
//	Scenario: 首次設定模式下資料 API 回 503
//	  Given 尚未設定、停在 setup 模式的實例
//	  When 讀取與新增待辦、列出與新增待辦類型、查已完成待辦
//	  Then 每個請求都回 503 與 {"ok":false,"error":…}，且沒有寫入任何資料
//
//	對應 openspec daily-planning: Todo list API、Todo write API
func Test_ConsoleTodos_UnavailableInSetupMode(t *testing.T) {
	verifies(t, "daily-planning", "Todo list API")
	verifies(t, "daily-planning", "Todo write API")
	ctx := harness.NewContext(t, testTimeout)
	inst := harness.Start(ctx, t, harness.Options{SetupOnly: true})

	tests := []struct {
		name      string
		method    string
		path      string
		body      map[string]any
		wantError string
	}{
		{name: "list todos", method: http.MethodGet, path: "/api/todos", wantError: "服務未就緒，無法管理待辦"},
		{name: "create todo", method: http.MethodPost, path: "/api/todos", body: map[string]any{"title": "x"}, wantError: "服務未就緒，無法管理待辦"},
		{name: "todo detail", method: http.MethodGet, path: "/api/todos/1", wantError: "服務未就緒，無法管理待辦"},
		{name: "completed todos", method: http.MethodGet, path: "/api/todos/completed?from=2026-01-01&to=2026-01-02", wantError: "服務未就緒，無法管理待辦"},
		{name: "list todo types", method: http.MethodGet, path: "/api/todo-types", wantError: "服務未就緒，無法管理待辦類型"},
		{name: "create todo type", method: http.MethodPost, path: "/api/todo-types", body: map[string]any{"name": "工作"}, wantError: "服務未就緒，無法管理待辦類型"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			body := inst.Console.Expect(ctx, t, http.StatusServiceUnavailable, testCase.method, testCase.path, testCase.body).DecodeObject(t)

			if body["ok"] != false || body["error"] != testCase.wantError {
				t.Fatalf("body = %v, want ok false and error %q", body, testCase.wantError)
			}
		})
	}
}
