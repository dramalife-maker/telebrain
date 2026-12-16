package todo_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	inboxcommand "telebrain/application/inbox/command"
	inboxquery "telebrain/application/inbox/query"
	todocommand "telebrain/application/todo/command"
	todoquery "telebrain/application/todo/query"
	"telebrain/application/todo/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	todoctrl "telebrain/controllers/todo"
	"telebrain/domain/inbox"
	"telebrain/domain/todo"

	"github.com/gofiber/fiber/v3"
)

var fixedNow = time.Date(2026, 11, 5, 17, 0, 0, 0, time.UTC)

func whenOf(text string) *todo.When {
	when, err := todo.ParseWhen(text)
	if err != nil {
		panic(err)
	}
	return &when
}

// fakeAdviceSync links the todos it holds to an advice; a resume of one records its id.
type fakeAdviceSync struct {
	links   map[int64]inbox.TodoSync
	resumed []int64
}

func (sync *fakeAdviceSync) SyncOfTodo(_ context.Context, todoID int64) (inbox.TodoSync, bool, error) {
	link, found := sync.links[todoID]
	return link, found, nil
}

func (sync *fakeAdviceSync) ResumeSync(_ context.Context, todoID int64, _ string, _ time.Time) error {
	sync.resumed = append(sync.resumed, todoID)
	return nil
}

func newApp(t *testing.T) (*fiber.App, *fake.Todos) {
	t.Helper()
	app, todos, _ := newAppWithAdvice(t)
	return app, todos
}

func newAppWithAdvice(t *testing.T) (*fiber.App, *fake.Todos, *fakeAdviceSync) {
	t.Helper()
	sync := &fakeAdviceSync{links: map[int64]inbox.TodoSync{}}
	todos, publisher := fake.NewTodos(), &fake.Publisher{}
	todos.Types[1] = "工作"
	clock := func() time.Time { return fixedNow }
	controller := todoctrl.NewController(
		todocommand.NewCreateTodo(todos, publisher, clock),
		todocommand.NewUpdateTodo(todos, publisher, clock),
		todoquery.NewListActiveTodos(todos, clock),
		todoquery.NewListCompletedTodos(todos),
		todoquery.NewGetTodo(todos),
		inboxquery.NewTodoAdviceSync(sync),
		inboxcommand.NewResumeAdviceSync(sync, nil, clock),
	)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/todos", handler.ResponseHandler(controller.List))
	app.Post("/api/todos", handler.BodyHandler(controller.Create, handler.WithUnmarshalMessage("請求無法解析")))
	app.Get("/api/todos/completed", handler.QueryHandler(controller.ListCompleted))
	app.Get("/api/todos/:id", handler.ResponseHandler(controller.Get))
	app.Patch("/api/todos/:id", handler.BodyHandler(controller.Update, handler.WithUnmarshalMessage("請求無法解析")))
	app.Post("/api/todos/:id/advice-sync/resume", handler.EmptyHandler(controller.ResumeAdviceSync))
	return app, todos, sync
}

func send(t *testing.T, app *fiber.App, method, path, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// Feature: 控制台待辦寫入
//
//	Scenario: 新增待辦（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 一個空的待辦清單
//	  When POST 帶標題、只帶內文、空白內容、壞日期、未知類型
//	  Then 回傳 201 與 id，或對應的狀態碼與錯誤文字；只帶內文時內文成為標題
func Test_Controller_Create_Table(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "title", body: `{"title":"  買牛奶  ","due_at":"2026-12-01 09:00"}`, wantStatus: http.StatusCreated, wantBody: `{"ok":true,"id":1}`},
		{name: "content only", body: `{"content":"只有內文"}`, wantStatus: http.StatusCreated, wantBody: `{"ok":true,"id":1}`},
		{name: "blank", body: `{"title":"  ","content":" "}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"標題不能空白"}`},
		{name: "bad date", body: `{"title":"x","due_at":"明天"}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"日期格式須為 YYYY-MM-DD 或 YYYY-MM-DD HH:MM"}`},
		{name: "unknown type", body: `{"title":"x","type_id":99}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"找不到這個類型"}`},
		{name: "unparsable", body: `{`, wantStatus: http.StatusBadRequest},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, _ := newApp(t)

			status, body := send(t, app, http.MethodPost, "/api/todos", testCase.body)

			if status != testCase.wantStatus || (testCase.wantBody != "" && body != testCase.wantBody) {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}

// Feature: 控制台待辦寫入
//
//	Scenario: 只帶內文時內文成為標題、內文清空（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 空清單
//	  When POST 只帶 content
//	  Then 待辦標題為該內文且內文為空
func Test_Controller_Create_ContentBecomesTitle(t *testing.T) {
	app, todos := newApp(t)

	send(t, app, http.MethodPost, "/api/todos", `{"content":"只有內文"}`)

	row, err := todos.Get(t.Context(), 1)
	if err != nil || row.Title != "只有內文" || row.Content != "" {
		t.Fatalf("row = %+v err = %v", row, err)
	}
}

// Feature: 控制台待辦寫入
//
//	Scenario: 更新待辦的欄位語意（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 一筆有類型與期限的待辦
//	  When PATCH 各種欄位組合
//	  Then null 清除、省略不改、型別錯誤與不存在回對應狀態碼與文字
func Test_Controller_Update_Table(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "clear due and type with null", path: "/api/todos/1", body: `{"due_at":null,"type_id":null}`, wantStatus: http.StatusOK, wantBody: `{"ok":true}`},
		{name: "blank type id string clears", path: "/api/todos/1", body: `{"type_id":""}`, wantStatus: http.StatusOK, wantBody: `{"ok":true}`},
		{name: "numeric string type id", path: "/api/todos/1", body: `{"type_id":"1"}`, wantStatus: http.StatusOK, wantBody: `{"ok":true}`},
		{name: "unknown todo", path: "/api/todos/987654", body: `{"title":"x"}`, wantStatus: http.StatusNotFound, wantBody: `{"ok":false,"error":"找不到待辦"}`},
		{name: "invalid status", path: "/api/todos/1", body: `{"status":"bogus"}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"status 須為 open、doing、done 或 cancelled"}`},
		{name: "blank title", path: "/api/todos/1", body: `{"title":""}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"標題不能空白"}`},
		{name: "null title", path: "/api/todos/1", body: `{"title":null}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"標題不能空白"}`},
		{name: "due must be text", path: "/api/todos/1", body: `{"due_at":5}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"欄位須為字串或 null"}`},
		{name: "type id must be numeric", path: "/api/todos/1", body: `{"type_id":"abc"}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"找不到這個類型"}`},
		{name: "id must be an integer", path: "/api/todos/abc", body: `{}`, wantStatus: http.StatusBadRequest},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, todos := newApp(t)
			typeID, due := int64(1), whenOf("2026-12-01")
			todos.Seed(todo.Todo{Title: "既有", Status: todo.StatusOpen, TypeID: &typeID, DueAt: due})

			status, body := send(t, app, http.MethodPatch, testCase.path, testCase.body)

			if status != testCase.wantStatus || (testCase.wantBody != "" && body != testCase.wantBody) {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}

// Feature: 控制台待辦清單
//
//	Scenario: 清單欄位拆出日期與時間並帶類型、來源與參數（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 一筆有類型、開始、期限、來源與參數的待辦
//	  When GET /api/todos
//	  Then 回傳 today、timezone、truncated 與該待辦的完整欄位
func Test_Controller_List_ShapesTodo(t *testing.T) {
	app, todos := newApp(t)
	typeID, typeName, start, due := int64(1), "工作", whenOf("2026-12-01 09:00"), whenOf("2026-12-02")
	sourceType, source, params := "manual", "{}", `{"a":"b"}`
	todos.Seed(todo.Todo{
		Title: " 標題 ", Content: "內文", Status: todo.StatusDoing, TypeID: &typeID, TypeName: &typeName,
		StartAt: start, DueAt: due, SourceType: &sourceType, Source: &source, Params: &params,
	})
	todos.Seed(todo.Todo{Title: "  ", Status: todo.StatusOpen})

	status, body := send(t, app, http.MethodGet, "/api/todos", "")

	var decoded struct {
		OK        bool   `json:"ok"`
		Today     string `json:"today"`
		Timezone  string `json:"timezone"`
		Truncated bool   `json:"truncated"`
		Todos     []struct {
			Title     *string `json:"title"`
			StartDate *string `json:"start_date"`
			StartTime *string `json:"start_time"`
			DueDate   *string `json:"due_date"`
			DueTime   *string `json:"due_time"`
			Type      *struct {
				Name string `json:"name"`
			} `json:"type"`
			Source json.RawMessage `json:"source"`
			Params *struct {
				A string `json:"a"`
			} `json:"params"`
		} `json:"todos"`
	}
	if err := json.Unmarshal([]byte(body), &decoded); err != nil || status != http.StatusOK || len(decoded.Todos) != 2 {
		t.Fatalf("status %d body %s err %v", status, body, err)
	}
	first, second := decoded.Todos[0], decoded.Todos[1]
	if !decoded.OK || decoded.Today != "2026-11-06" || decoded.Timezone != "Asia/Taipei" || decoded.Truncated {
		t.Fatalf("envelope: %s", body)
	}
	if first.Title == nil || *first.Title != "標題" || *first.StartDate != "2026-12-01" || *first.StartTime != "09:00" ||
		*first.DueDate != "2026-12-02" || first.DueTime != nil || first.Type == nil || first.Type.Name != "工作" || first.Params == nil || first.Params.A != "b" || string(first.Source) != "{}" {
		t.Fatalf("first todo: %s", body)
	}
	if second.Title != nil || second.Type != nil || string(second.Source) != "null" || second.Params != nil {
		t.Fatalf("second todo: %s", body)
	}
}

// Feature: 控制台已完成待辦
//
//	Scenario: 日期範圍不合法時回 400 與說明（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 各種不合法或合法的 from、to
//	  When GET /api/todos/completed
//	  Then 不合法回 400 與固定訊息，合法回 200 與 todos 陣列
func Test_Controller_ListCompleted_Table(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantStatus int
		wantBody   string
	}{
		{name: "valid range", query: "?from=2026-11-06&to=2026-11-06", wantStatus: http.StatusOK, wantBody: `{"ok":true,"todos":[]}`},
		{name: "bad from", query: "?from=x&to=2026-11-06", wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"from 須為 YYYY-MM-DD"}`},
		{name: "reversed", query: "?from=2026-11-07&to=2026-11-06", wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"from 不可晚於 to"}`},
		{name: "too long", query: "?from=2026-01-01&to=2026-12-31", wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"日期範圍不可超過 42 天"}`},
		{name: "missing", query: "", wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"from 須為 YYYY-MM-DD"}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, _ := newApp(t)

			status, body := send(t, app, http.MethodGet, "/api/todos/completed"+testCase.query, "")

			if status != testCase.wantStatus || body != testCase.wantBody {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}

// Feature: 控制台單筆待辦
//
//	Scenario: 已完成且有開始的待辦回傳與清單相同的完整欄位（daily-planning: Done todo with a start）
//	  Given 一筆已完成、有開始、期限、類型、參數、來源與完成時間的待辦
//	  When GET /api/todos/{id}
//	  Then 200，todo 帶齊所有欄位
//
// spectra-scenario: daily-planning / Done todo with a start
func Test_Controller_Get_ReturnsEveryFieldOfADoneTodo(t *testing.T) {
	app, todos := newApp(t)
	typeID, completedAt := int64(1), fixedNow
	sourceType, source, params := "inbox_advice", `{"advice_id":56}`, `{"a":"b"}`
	id := todos.Seed(todo.Todo{
		Title: "寫報告", Content: "內文", Status: todo.StatusDone, TypeID: &typeID,
		StartAt: whenOf("2026-11-05 09:30"), DueAt: whenOf("2026-11-06"), CompletedAt: &completedAt,
		SourceType: &sourceType, Source: &source, Params: &params,
	})

	status, body := send(t, app, http.MethodGet, "/api/todos/"+strconv.FormatInt(id, 10), "")

	want := `{"ok":true,"todo":{"id":1,"title":"寫報告","content":"內文","status":"done","due_at":"2026-11-06","due_date":"2026-11-06","due_time":null,` +
		`"start_at":"2026-11-05 09:30","start_date":"2026-11-05","start_time":"09:30","type":{"id":1,"name":"工作"},` +
		`"completed_at":"2026-11-06 01:00:00+08:00","source_type":"inbox_advice","source":{"advice_id":56},"params":{"a":"b"}}}`
	if status != http.StatusOK || body != want {
		t.Fatalf("status %d\n got %s\nwant %s", status, body, want)
	}
}

// Feature: 控制台單筆待辦
//
//	Scenario: 不存在的 id 回 404，不是整數回 400（daily-planning: Unknown todo）
//	  Given 一筆既有待辦
//	  When GET 不存在的 id 與非整數 id
//	  Then 依序 404 找不到待辦、400
//
// spectra-scenario: daily-planning / Unknown todo
func Test_Controller_Get_RefusesUnknownAndInvalidIDs(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
	}{
		{name: "unknown", path: "/api/todos/987654", wantStatus: http.StatusNotFound, wantBody: `{"ok":false,"error":"找不到待辦"}`},
		{name: "not an integer", path: "/api/todos/abc", wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"id 須為整數"}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, todos := newApp(t)
			todos.Seed(todo.Todo{Title: "既有", Status: todo.StatusOpen})

			status, body := send(t, app, http.MethodGet, testCase.path, "")

			if status != testCase.wantStatus || body != testCase.wantBody {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}

// Feature: 控制台待辦寫入
//
//	Scenario: 請求裡不認識的欄位被忽略，標題裡的 SQL 字元原樣存回（daily-planning: Request text cannot change the SQL）
//	  Given 一筆 open 的待辦
//	  When PATCH 帶標題 x', status = 'done' -- 與一個叫 status = 'done' 的欄位
//	  Then 200；標題原樣存回、狀態仍是 open、沒有完成時間
//
// spectra-scenario: daily-planning / Request text cannot change the SQL
func Test_Controller_Patch_IgnoresUnknownFieldsAndKeepsSQLTextAsTitle(t *testing.T) {
	app, todos := newApp(t)
	id := todos.Seed(todo.Todo{Title: "既有", Status: todo.StatusOpen})

	status, body := send(t, app, http.MethodPatch, "/api/todos/"+strconv.FormatInt(id, 10), `{"title":"x', status = 'done' --","status = 'done'":1}`)

	got, _ := todos.Get(context.Background(), id)
	if status != http.StatusOK || got.Title != "x', status = 'done' --" || got.Status != todo.StatusOpen || got.CompletedAt != nil {
		t.Fatalf("status %d body %s todo %+v", status, body, got)
	}
}

// Feature: 控制台待辦寫入
//
//	Scenario: 新增時可帶狀態 open 或 doing，其他回 400（daily-planning: Quick add todo）
//	  Given 一個空的待辦清單
//	  When POST 帶 status doing、done
//	  Then doing 建立進行中的待辦；done 回 400「狀態不正確」那類訊息且沒有寫入
//
// spectra-scenario: daily-planning / Form submits all fields
func Test_Controller_Create_Status(t *testing.T) {
	app, todos := newApp(t)

	doingStatus, _ := send(t, app, http.MethodPost, "/api/todos", `{"title":"報價單","status":"doing"}`)
	doneStatus, doneBody := send(t, app, http.MethodPost, "/api/todos", `{"title":"報價單","status":"done"}`)

	row, err := todos.Get(t.Context(), 1)
	if doingStatus != http.StatusCreated || err != nil || row.Status != todo.StatusDoing {
		t.Fatalf("doing: %d, row %+v (%v)", doingStatus, row, err)
	}
	if _, missing := todos.Get(t.Context(), 2); doneStatus != http.StatusBadRequest || !strings.Contains(doneBody, `"ok":false`) || missing == nil {
		t.Fatalf("done: %d %s", doneStatus, doneBody)
	}
}

// Feature: 控制台待辦的建議同步狀態與恢復
//
//	Scenario: 只有連到建議的待辦有 advice_sync（advice-todo-sync: Owner edits stop the sync until resumed）
//	  Given 一張連到建議、停止更新的待辦與一張沒連的待辦
//	  When 讀單一待辦
//	  Then 前者回 advice_sync 為 stopped，後者沒有這個欄位
//
// spectra-scenario: advice-todo-sync / Edited todo is kept
func Test_Controller_Get_ReportsAdviceSync(t *testing.T) {
	app, _, sync := newAppWithAdvice(t)
	send(t, app, http.MethodPost, "/api/todos", `{"title":"有建議"}`)
	send(t, app, http.MethodPost, "/api/todos", `{"title":"沒建議"}`)
	sync.links[1] = inbox.TodoSync{State: inbox.AdviceSyncStopped}

	_, linked := send(t, app, http.MethodGet, "/api/todos/1", "")
	_, unlinked := send(t, app, http.MethodGet, "/api/todos/2", "")

	if !strings.Contains(linked, `"advice_sync":"stopped"`) || strings.Contains(unlinked, "advice_sync") {
		t.Fatalf("linked %s\nunlinked %s", linked, unlinked)
	}
}

// Feature: 控制台待辦的建議同步狀態與恢復
//
//	Scenario: 恢復的結果以狀態碼與白話文字回答（advice-todo-sync: Owner edits stop the sync until resumed）
//	  Given 可恢復、已完成、沒連建議、原始訊息不在、不存在的待辦
//	  When POST 恢復自動更新
//	  Then 依序 200、409、409、409、404；只有可恢復的那張被寫
//
// spectra-scenario: advice-todo-sync / Resume restores sync
func Test_Controller_ResumeAdviceSync_Table(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		link       *inbox.TodoSync
		wantStatus int
		wantBody   string
	}{
		{name: "stopped", id: "1", link: &inbox.TodoSync{State: inbox.AdviceSyncStopped, Origin: "原文"}, wantStatus: http.StatusOK, wantBody: `{"ok":true}`},
		{name: "done", id: "1", link: &inbox.TodoSync{Closed: true, Origin: "原文"}, wantStatus: http.StatusConflict, wantBody: `{"ok":false,"error":"已完成或已取消的待辦不能恢復自動更新"}`},
		{name: "no advice", id: "1", wantStatus: http.StatusConflict, wantBody: `{"ok":false,"error":"這張待辦沒有連到建議"}`},
		{name: "no origin", id: "1", link: &inbox.TodoSync{}, wantStatus: http.StatusConflict, wantBody: `{"ok":false,"error":"找不到原始訊息紀錄，無法恢復自動更新"}`},
		{name: "no todo", id: "9", wantStatus: http.StatusNotFound, wantBody: `{"ok":false,"error":"找不到待辦"}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, _, sync := newAppWithAdvice(t)
			send(t, app, http.MethodPost, "/api/todos", `{"title":"待辦"}`)
			if testCase.link != nil {
				sync.links[1] = *testCase.link
			}

			status, body := send(t, app, http.MethodPost, "/api/todos/"+testCase.id+"/advice-sync/resume", "")

			if status != testCase.wantStatus || body != testCase.wantBody {
				t.Fatalf("status = %d body = %s", status, body)
			}
			if wrote := len(sync.resumed) == 1; wrote != (testCase.wantStatus == http.StatusOK) {
				t.Fatalf("resumed %v", sync.resumed)
			}
		})
	}
}
