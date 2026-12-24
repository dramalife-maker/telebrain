package setup_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telebrain/application/settings/command"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	setupctrl "telebrain/controllers/setup"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"

	"github.com/gofiber/fiber/v3"
)

type portRuntime struct{ isFree bool }

func (portRuntime) BoundPort() *uint16                  { return nil }
func (runtime portRuntime) IsPortAvailable(uint16) bool { return runtime.isFree }
func (portRuntime) MarkPendingApply()                   {}

type loadedSettings struct{}

func (loadedSettings) Load(context.Context) (settingsdomain.LoadResult, error) {
	return settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: settingsdomain.NewFirstRunConfig()}, nil
}

func (loadedSettings) Save(context.Context, settingsdomain.Config) error { return nil }

type setupStatus runtimedomain.Snapshot

func (status setupStatus) Snapshot() runtimedomain.Snapshot { return runtimedomain.Snapshot(status) }

type applyResult struct{ err error }

func (result applyResult) Apply(context.Context) error { return result.err }

// Feature: 換用空的 port API
//
//	Scenario: 成功回 port；沒有衝突與全滿回 409；套用被拒回 ok false
//	  Given 各種狀態
//	  When POST use-free-port
//	  Then 得到對應的狀態碼與 body
func Test_Controller_UseFreePort_Answers(t *testing.T) {
	occupied := uint16(8765)
	conflict := setupStatus{Mode: entity.ModeSetup, OccupiedPort: &occupied}
	tests := []struct {
		name       string
		status     setupStatus
		isFree     bool
		applyErr   error
		wantStatus int
		wantBody   string
	}{
		{name: "switched", status: conflict, isFree: true, wantStatus: http.StatusOK, wantBody: `{"ok":true,"port":8765}`},
		{name: "no conflict", status: setupStatus{Mode: entity.ModeSetup}, isFree: true, wantStatus: http.StatusConflict, wantBody: `{"ok":false,"error":"目前沒有 port 衝突"}`},
		{name: "full range", status: conflict, wantStatus: http.StatusConflict, wantBody: `{"ok":false,"error":"8765 到 8865 的 port 都被占用，請關掉占用它們的程式後再試"}`},
		{name: "apply rejected", status: conflict, isFree: true, applyErr: errors.New("boom"), wantStatus: http.StatusOK, wantBody: `{"ok":false,"error":"apply settings: boom"}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			freePort := command.NewUseFreePort(loadedSettings{}, portRuntime{isFree: testCase.isFree}, testCase.status, applyResult{err: testCase.applyErr})
			app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
			app.Post("/use-free-port", handler.EmptyHandler(setupctrl.NewController(nil, nil, nil, freePort, nil, nil, nil).UseFreePort))

			response, err := app.Test(httptest.NewRequest(http.MethodPost, "/use-free-port", nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, _ := io.ReadAll(response.Body)

			if response.StatusCode != testCase.wantStatus || string(body) != testCase.wantBody {
				t.Fatalf("status %d body %s", response.StatusCode, body)
			}
		})
	}
}
