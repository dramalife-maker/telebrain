package session_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telebrain/application/session/query"
	"telebrain/application/session/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	sessionctrl "telebrain/controllers/session"
	"telebrain/domain/session"

	"github.com/gofiber/fiber/v3"
)

// Feature: 控制台 session 清單
//
//	Scenario: 列出 session 與摘要（go-commands-memory: Session context injection parity）
//	  Given 一筆帶摘要的主聊天 session
//	  When GET /api/sessions
//	  Then 回傳 {ok, sessions}，每筆含 chat_id、thread_id、acp_session_id、agent、project_name、summary 與台灣時間加 +08:00 的 updated_at；沒有紀錄時 sessions 是空陣列
func Test_Controller_List(t *testing.T) {
	repository := fake.NewSessions()
	updatedAt := time.Date(2026, 11, 21, 2, 44, 0, 0, time.UTC)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/sessions", handler.ResponseHandler(sessionctrl.NewController(query.NewListSessions(repository)).List))
	get := func() (int, string) {
		response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/sessions", nil))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(body)
	}

	emptyStatus, emptyBody := get()
	_ = repository.Upsert(context.Background(), session.Record{ChatID: "1001", ACPSessionID: "acp-1", Agent: "claude-code"}, updatedAt)
	_ = repository.SetSummary(context.Background(), "1001", nil, "上次在談報價", updatedAt)
	status, body := get()

	if emptyStatus != http.StatusOK || emptyBody != `{"ok":true,"sessions":[]}` {
		t.Fatalf("empty: %d %s", emptyStatus, emptyBody)
	}
	want := `{"ok":true,"sessions":[{"chat_id":"1001","thread_id":null,"acp_session_id":"acp-1","agent":"claude-code","project_name":null,"summary":"上次在談報價","updated_at":"2026-11-21 10:44:00+08:00"}]}`
	if status != http.StatusOK || body != want {
		t.Fatalf("list: %d %s", status, body)
	}
}
