package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telebrain/controllers/middleware"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"

	"github.com/gofiber/fiber/v3"
)

type fixedMode entity.Mode

func (mode fixedMode) Snapshot() runtimedomain.Snapshot {
	return runtimedomain.Snapshot{Mode: entity.Mode(mode)}
}

// Feature: 資料 API 的就緒檢查
//
//	Scenario: 首次設定模式時資料 API 回 503，不進入 handler（go-telegram-brain: Setup mode data API unavailability parity）
//	  Given 帶就緒檢查的路由，訊息為「服務未就緒，無法管理待辦」
//	  When 在 setup 模式與 running 模式各請求一次
//	  Then setup 模式回 503 與 {"ok":false,"error":訊息} 且不呼叫 handler；running 模式交給 handler
func Test_RequireRunning_Table(t *testing.T) {
	tests := []struct {
		name        string
		mode        entity.Mode
		wantStatus  int
		wantBody    string
		wantHandled bool
	}{
		{name: "setup mode", mode: entity.ModeSetup, wantStatus: http.StatusServiceUnavailable, wantBody: `{"ok":false,"error":"服務未就緒，無法管理待辦"}`},
		{name: "running mode", mode: entity.ModeRunning, wantStatus: http.StatusOK, wantBody: "handled", wantHandled: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handled := false
			app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
			app.Get("/api/todos", middleware.RequireRunning(fixedMode(testCase.mode), "服務未就緒，無法管理待辦"), func(ctx fiber.Ctx) error {
				handled = true
				return ctx.SendString("handled")
			})

			response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/todos", nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, _ := io.ReadAll(response.Body)

			if response.StatusCode != testCase.wantStatus || string(body) != testCase.wantBody || handled != testCase.wantHandled {
				t.Fatalf("status=%d body=%s handled=%v", response.StatusCode, body, handled)
			}
		})
	}
}
