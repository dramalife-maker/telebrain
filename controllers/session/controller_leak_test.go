package session_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/application/session/query"
	"telebrain/application/session/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	sessionctrl "telebrain/controllers/session"

	"github.com/gofiber/fiber/v3"
)

// Feature: 控制台 session 清單
//
//	Scenario: 儲存層失敗時回固定的 Rust 版訊息，內部錯誤文字不進回應（go-gate-parity-fixes: API errors do not expose internal error text）
//	  Given 儲存層每次呼叫都失敗並帶內部文字「disk is gone」
//	  When GET /api/sessions
//	  Then 回 500 與「列出 session 失敗」，回應不含「disk」
func Test_Controller_List_StoreFailure_ShowsFixedMessage(t *testing.T) {
	repository := fake.NewSessions()
	repository.FailWith = errors.New("disk is gone")
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/sessions", handler.ResponseHandler(sessionctrl.NewController(query.NewListSessions(repository)).List))

	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/sessions", nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	body := string(content)

	if response.StatusCode != http.StatusInternalServerError || body != `{"ok":false,"error":"列出 session 失敗"}` || strings.Contains(body, "disk") {
		t.Fatalf("status = %d body = %s", response.StatusCode, body)
	}
}
