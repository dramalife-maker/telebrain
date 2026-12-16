package middleware_test

import (
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/controllers/middleware"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// Feature: API 錯誤回應不外洩內部錯誤
//
//	Scenario: 帶有內部原因的錯誤只回固定訊息，原因不進回應（go-gate-parity-fixes: API errors do not expose internal error text）
//	  Given 一個 handler 回傳 ErrUnknown（訊息「列出記憶失敗」）並附上內部原因「disk is gone」
//	  When 請求該路由
//	  Then 狀態碼 500、內文 error 為「列出記憶失敗」，不含「disk is gone」；原因仍可由 errors.Is 取回
func Test_ErrorHandler_DoesNotExposeTheCause(t *testing.T) {
	cause := errors.New("disk is gone")
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/boom", func(fiber.Ctx) error {
		return errorpkg.ErrUnknown.Err().WithMessage("列出記憶失敗").WithCause(cause)
	})

	response, err := app.Test(httptest.NewRequest("GET", "/boom", nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)

	if response.StatusCode != 500 || string(body) != `{"ok":false,"error":"列出記憶失敗"}` || strings.Contains(string(body), "disk") {
		t.Fatalf("status %d body %s", response.StatusCode, body)
	}
	if !errors.Is(errorpkg.ErrUnknown.Err().WithCause(cause), cause) {
		t.Fatal("the cause was not kept for the log")
	}
}
