package memory_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/application/memory/command"
	"telebrain/application/memory/query"
	"telebrain/application/memory/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/controllers/handler"
	memoryctrl "telebrain/controllers/memory"
	"telebrain/controllers/middleware"
	"telebrain/domain/memory"

	"github.com/gofiber/fiber/v3"
)

type fixedLabels map[string]string

func (labels fixedLabels) Handle(context.Context) (map[string]string, error) { return labels, nil }

func newApp(t *testing.T) (*fiber.App, *fake.Memories, *todofake.Publisher) {
	t.Helper()
	repository, publisher := fake.NewMemories(), &todofake.Publisher{}
	controller := memoryctrl.NewController(
		query.NewListAllMemories(repository),
		fixedLabels{"1001": "工程群"},
		command.NewAddMemory(repository, publisher, time.Now),
		command.NewUpdateMemory(repository, publisher, time.Now),
		command.NewRemoveMemory(repository, publisher),
	)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/memories", handler.ResponseHandler(controller.List))
	app.Post("/api/memories", handler.BodyHandler(controller.Create, handler.WithUnmarshalMessage("請求無法解析")))
	app.Put("/api/memories/:id", handler.BodyHandler(controller.Update, handler.WithUnmarshalMessage("請求無法解析")))
	app.Delete("/api/memories/:id", handler.ResponseHandler(controller.Delete))
	return app, repository, publisher
}

func send(t *testing.T, app *fiber.App, method, path, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// Feature: 控制台記憶 API
//
//	Scenario: 新增、列出（含全域旗標與聊天室標籤）、更新、刪除（go-commands-memory: Long-term memory parity）
//	  Given 空的記憶庫與標籤「1001 → 工程群」
//	  When 新增一筆全域與一筆聊天室 1001 話題 11 的記憶，列出，更新與刪除
//	  Then 新增回傳 {ok,id}；列出含 chat_id、message_thread_id、is_global 與 chat_label（全域為 null）；更新與刪除回 {ok:true}，並各發布 memory
func Test_Controller_MemoryLifecycle(t *testing.T) {
	app, _, publisher := newApp(t)

	_, globalBody := send(t, app, http.MethodPost, "/api/memories", `{"content":"全域規則"}`)
	_, scopedBody := send(t, app, http.MethodPost, "/api/memories", `{"content":" 話題的事 ","chat_id":"1001","message_thread_id":"11"}`)
	status, listBody := send(t, app, http.MethodGet, "/api/memories", "")
	updateStatus, updateBody := send(t, app, http.MethodPut, "/api/memories/2", `{"content":"改過"}`)
	deleteStatus, deleteBody := send(t, app, http.MethodDelete, "/api/memories/1", "")

	if globalBody != `{"ok":true,"id":1}` || scopedBody != `{"ok":true,"id":2}` {
		t.Fatalf("create bodies: %s %s", globalBody, scopedBody)
	}
	wantList := `{"ok":true,"memories":[` +
		`{"id":1,"content":"全域規則","chat_id":null,"message_thread_id":null,"is_global":true,"chat_label":null},` +
		`{"id":2,"content":"話題的事","chat_id":"1001","message_thread_id":"11","is_global":false,"chat_label":"工程群"}]}`
	if status != http.StatusOK || listBody != wantList {
		t.Fatalf("list: %d %s", status, listBody)
	}
	if updateStatus != http.StatusOK || updateBody != `{"ok":true}` || deleteStatus != http.StatusOK || deleteBody != `{"ok":true}` {
		t.Fatalf("update %d %s, delete %d %s", updateStatus, updateBody, deleteStatus, deleteBody)
	}
	if len(publisher.Topics()) != 4 {
		t.Fatalf("published %v", publisher.Topics())
	}
}

// Feature: 控制台記憶 API
//
//	Scenario: 寫入被拒時的狀態碼與文字（go-commands-memory: Long-term memory parity）
//	  Given 全域範圍已滿 100 筆、一筆話題記憶
//	  When 新增空白、過長、滿額的全域記憶，更新成空白與過長，更新與刪除不存在的 id
//	  Then 新增與更新回 400 與固定文字；不存在的 id 回 404「找不到該記憶」
func Test_Controller_MemoryWrites_Reject_Table(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "blank content", method: http.MethodPost, path: "/api/memories", body: `{"content":" "}`, wantStatus: 400, wantBody: `{"ok":false,"error":"記憶內容不可為空"}`},
		{name: "content too long", method: http.MethodPost, path: "/api/memories", body: `{"content":"` + strings.Repeat("字", memory.MaxChars+1) + `"}`, wantStatus: 400, wantBody: `{"ok":false,"error":"記憶內容超過字數上限"}`},
		{name: "scope full", method: http.MethodPost, path: "/api/memories", body: `{"content":"第 101 筆"}`, wantStatus: 400, wantBody: `{"ok":false,"error":"此範圍記憶筆數已達上限"}`},
		{name: "update to blank", method: http.MethodPut, path: "/api/memories/1", body: `{"content":""}`, wantStatus: 400, wantBody: `{"ok":false,"error":"記憶內容不可為空"}`},
		{name: "update too long", method: http.MethodPut, path: "/api/memories/1", body: `{"content":"` + strings.Repeat("字", memory.MaxChars+1) + `"}`, wantStatus: 400, wantBody: `{"ok":false,"error":"記憶內容超過字數上限"}`},
		{name: "update unknown", method: http.MethodPut, path: "/api/memories/999", body: `{"content":"x"}`, wantStatus: 404, wantBody: `{"ok":false,"error":"找不到該記憶"}`},
		{name: "delete unknown", method: http.MethodDelete, path: "/api/memories/999", wantStatus: 404, wantBody: `{"ok":false,"error":"找不到該記憶"}`},
		{name: "id must be an integer", method: http.MethodDelete, path: "/api/memories/abc", wantStatus: 400},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, repository, _ := newApp(t)
			for range memory.MaxCount {
				_, _ = repository.Insert(context.Background(), "全域", memory.Scope{}, time.Now())
			}

			status, body := send(t, app, testCase.method, testCase.path, testCase.body)

			if status != testCase.wantStatus || (testCase.wantBody != "" && body != testCase.wantBody) {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}
