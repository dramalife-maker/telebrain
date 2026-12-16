package handler_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"

	"github.com/gofiber/fiber/v3"
)

// Feature: 空請求處理器
//
//	Scenario: 處理函式自己寫回應，錯誤交給伺服器的錯誤處理器（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 一個寫入 202 與內容的處理函式，與一個回傳錯誤的處理函式
//	  When 各送一個請求
//	  Then 前者原樣回 202 與內容；後者回 500 與 {"ok":false,"error":...}
func Test_EmptyHandler_WritesItsOwnResponseOrReturnsTheError(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/written", handler.EmptyHandler(func(req *handler.EmptyRequest) error {
		return req.Ctx.Status(fiber.StatusAccepted).JSON(fiber.Map{"ok": true})
	}))
	app.Get("/failed", handler.EmptyHandler(func(*handler.EmptyRequest) error { return errors.New("boom") }))
	get := func(path string) (int, string) {
		response, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(body)
	}

	writtenStatus, writtenBody := get("/written")
	failedStatus, failedBody := get("/failed")

	if writtenStatus != http.StatusAccepted || writtenBody != `{"ok":true}` || failedStatus != http.StatusInternalServerError || failedBody != `{"ok":false,"error":"boom"}` {
		t.Fatalf("written %d %s, failed %d %s", writtenStatus, writtenBody, failedStatus, failedBody)
	}
}
