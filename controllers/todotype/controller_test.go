package todotype_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/application/todo/unit_test/fake"
	todotypecommand "telebrain/application/todotype/command"
	todotypequery "telebrain/application/todotype/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	todotypectrl "telebrain/controllers/todotype"

	"github.com/gofiber/fiber/v3"
)

func newApp(t *testing.T) *fiber.App {
	t.Helper()
	store, publisher := fake.NewTypeStore(), &fake.Publisher{}
	store.Connectors[5] = true
	controller := todotypectrl.NewController(
		todotypequery.NewListTodoTypes(store),
		todotypecommand.NewCreateTodoType(store, publisher),
		todotypecommand.NewUpdateTodoType(store, publisher),
		todotypecommand.NewDeleteTodoType(store, publisher, time.Now),
		nil,
	)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/todo-types", handler.ResponseHandler(controller.List))
	app.Post("/api/todo-types", handler.BodyHandler(controller.Create, handler.WithUnmarshalMessage("請求無法解析")))
	app.Patch("/api/todo-types/:id", handler.BodyHandler(controller.Update, handler.WithUnmarshalMessage("請求無法解析")))
	app.Delete("/api/todo-types/:id", handler.ResponseHandler(controller.Delete))
	return app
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

// Feature: 控制台待辦類型 API
//
//	Scenario: 新增、更新、列出、刪除類型（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 空的類型清單與一個連接器 5
//	  When 新增「工作」，更新名稱、排序、連接器與說明，列出，刪除
//	  Then 各步驟回傳 201 與 id、{ok}、完整欄位清單與 cleared 數量
func Test_Controller_TypeLifecycle(t *testing.T) {
	app := newApp(t)

	createStatus, createBody := send(t, app, http.MethodPost, "/api/todo-types", `{"name":" 工作 "}`)
	updateStatus, updateBody := send(t, app, http.MethodPatch, "/api/todo-types/1", `{"name":"日常","sort_order":3,"connector_id":5,"ai_instruction":"說明"}`)
	listStatus, listBody := send(t, app, http.MethodGet, "/api/todo-types", "")
	deleteStatus, deleteBody := send(t, app, http.MethodDelete, "/api/todo-types/1", "")

	if createStatus != http.StatusCreated || createBody != `{"ok":true,"id":1}` {
		t.Fatalf("create: %d %s", createStatus, createBody)
	}
	if updateStatus != http.StatusOK || updateBody != `{"ok":true}` {
		t.Fatalf("update: %d %s", updateStatus, updateBody)
	}
	wantList := `{"ok":true,"types":[{"id":1,"name":"日常","sort_order":3,"todo_count":0,"connector_id":5,"ai_instruction":"說明"}]}`
	if listStatus != http.StatusOK || listBody != wantList {
		t.Fatalf("list: %d %s", listStatus, listBody)
	}
	if deleteStatus != http.StatusOK || deleteBody != `{"ok":true,"cleared":0}` {
		t.Fatalf("delete: %d %s", deleteStatus, deleteBody)
	}
}

// Feature: 控制台待辦類型 API
//
//	Scenario: 寫入失敗的狀態碼與文字（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 一個已存在的類型「工作」
//	  When 送出空名稱、過長名稱、重名、不存在的連接器、過長說明、不存在的類型與壞的 connector_id
//	  Then 回對應的狀態碼與固定錯誤文字
func Test_Controller_TypeWrites_Reject_Table(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "empty name", method: http.MethodPost, path: "/api/todo-types", body: `{"name":" "}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"類型名稱不可為空"}`},
		{name: "long name", method: http.MethodPost, path: "/api/todo-types", body: `{"name":"` + strings.Repeat("字", 21) + `"}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"類型名稱不可超過 20 字"}`},
		{name: "duplicate", method: http.MethodPost, path: "/api/todo-types", body: `{"name":"工作"}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"已有同名的類型"}`},
		{name: "unknown connector", method: http.MethodPatch, path: "/api/todo-types/1", body: `{"connector_id":99}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"找不到該連接器"}`},
		{name: "long instruction", method: http.MethodPatch, path: "/api/todo-types/1", body: `{"ai_instruction":"` + strings.Repeat("字", 1001) + `"}`, wantStatus: http.StatusBadRequest, wantBody: `{"ok":false,"error":"給助理的說明不可超過 1000 字"}`},
		{name: "missing type on update", method: http.MethodPatch, path: "/api/todo-types/404", body: `{"name":"x"}`, wantStatus: http.StatusNotFound, wantBody: `{"ok":false,"error":"找不到該類型"}`},
		{name: "missing type on delete", method: http.MethodDelete, path: "/api/todo-types/404", wantStatus: http.StatusNotFound, wantBody: `{"ok":false,"error":"找不到該類型"}`},
		{name: "connector id must be numeric", method: http.MethodPatch, path: "/api/todo-types/1", body: `{"connector_id":"x"}`, wantStatus: http.StatusBadRequest},
		{name: "id must be an integer", method: http.MethodDelete, path: "/api/todo-types/abc", wantStatus: http.StatusBadRequest},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app := newApp(t)
			send(t, app, http.MethodPost, "/api/todo-types", `{"name":"工作"}`)

			status, body := send(t, app, testCase.method, testCase.path, testCase.body)

			if status != testCase.wantStatus || (testCase.wantBody != "" && body != testCase.wantBody) {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}
