package routers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	onboardingcommand "telebrain/application/onboarding/command"
	logsctrl "telebrain/controllers/logs"
	"telebrain/controllers/middleware"
	onboardingctrl "telebrain/controllers/onboarding"
	statusctrl "telebrain/controllers/status"
	viewsctrl "telebrain/controllers/views"
	"telebrain/routers"

	"github.com/gofiber/fiber/v3"
)

type countingDismissals struct{ stored int }

func (*countingDismissals) Dismissed(context.Context) (bool, error) { return false, nil }

func (dismissals *countingDismissals) Dismiss(context.Context) error {
	dismissals.stored++
	return nil
}

// Feature: 收起下一步清單的路由
//
//	Scenario: 設定模式也能收起，但只接受同源請求
//	  Given 不在執行模式的控制台
//	  When 以 loopback Host POST /api/onboarding/dismiss，分別不帶 Origin、帶外部 Origin
//	  Then 前者 200 並寫入一次；後者 403 且不寫入
func Test_Console_OnboardingDismiss_SameOriginOnly(t *testing.T) {
	tests := []struct {
		name       string
		origin     string
		wantStatus int
		wantStored int
	}{
		{name: "same origin", wantStatus: http.StatusOK, wantStored: 1},
		{name: "cross origin", origin: "http://evil.com", wantStatus: http.StatusForbidden, wantStored: 0},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			dismissals := &countingDismissals{}
			onboarding := onboardingctrl.NewController(nil, nil, onboardingcommand.NewDismissChecklist(dismissals), fixedProvider{})
			app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
			files := fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}
			logs := logsctrl.NewController(filepath.Join(os.TempDir(), "telebrain-no-such-logs"), time.Now)
			routers.NewConsole(nil, statusctrl.NewController(fixedProvider{}), nil, nil, nil, nil, nil, nil, nil, nil, nil, viewsctrl.NewController(files), logs, nil, nil, nil, routers.Extras{Onboarding: onboarding}, fixedProvider{}).Register(app)
			request := httptest.NewRequest(http.MethodPost, "/api/onboarding/dismiss", nil)
			request.Host = "127.0.0.1:8765"
			if testCase.origin != "" {
				request.Header.Set("Origin", testCase.origin)
			}

			response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()

			if response.StatusCode != testCase.wantStatus || dismissals.stored != testCase.wantStored {
				t.Fatalf("status %d, stored %d", response.StatusCode, dismissals.stored)
			}
		})
	}
}
