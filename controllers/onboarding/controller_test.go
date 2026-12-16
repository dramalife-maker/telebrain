package onboarding_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	onboardingcommand "telebrain/application/onboarding/command"
	onboardingquery "telebrain/application/onboarding/query"
	userclientquery "telebrain/application/userclient/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	onboardingctrl "telebrain/controllers/onboarding"
	onboardingdomain "telebrain/domain/onboarding"
	"telebrain/domain/project"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"

	"github.com/gofiber/fiber/v3"
)

type fixedMode entity.Mode

func (mode fixedMode) Snapshot() runtimedomain.Snapshot {
	return runtimedomain.Snapshot{Mode: entity.Mode(mode)}
}

type storedSettings struct{}

func (storedSettings) Load(context.Context) (settingsdomain.LoadResult, error) {
	return settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: settingsdomain.NewFirstRunConfig()}, nil
}

func (storedSettings) Save(context.Context, settingsdomain.Config) error { return nil }

type turns onboardingdomain.BrainTurns

func (state turns) Turns() onboardingdomain.BrainTurns { return onboardingdomain.BrainTurns(state) }

type connectedAccount struct{}

func (connectedAccount) Handle(context.Context) userclientquery.Status {
	return userclientquery.Status{}
}

type oneProject struct{}

func (oneProject) Handle(context.Context) ([]project.Project, error) {
	return []project.Project{{ID: 1}}, nil
}

type startsAtLogin struct{}

func (startsAtLogin) Enabled() (bool, error) { return true, nil }

// dismissals is the stored dismissal; the errors replace the outcome of the matching call.
type dismissals struct {
	dismissed   bool
	readErr     error
	dismissErr  error
	dismissCall int
}

func (store *dismissals) Dismissed(context.Context) (bool, error) {
	return store.dismissed, store.readErr
}

func (store *dismissals) Dismiss(context.Context) error {
	store.dismissCall++
	if store.dismissErr == nil {
		store.dismissed = true
	}
	return store.dismissErr
}

func call(t *testing.T, mode entity.Mode, state turns, store *dismissals, method, target string) (int, string) {
	t.Helper()
	checklist := onboardingquery.NewGetChecklist(storedSettings{}, state, connectedAccount{}, oneProject{}, startsAtLogin{})
	controller := onboardingctrl.NewController(checklist, onboardingquery.NewGetDismissal(store), onboardingcommand.NewDismissChecklist(store), fixedMode(mode))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/onboarding", handler.ResponseHandler(controller.Get))
	app.Post("/api/onboarding/dismiss", handler.ResponseHandler(controller.Dismiss))
	response, err := app.Test(httptest.NewRequest(method, target, nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

func get(t *testing.T, mode entity.Mode, state turns, store *dismissals) (int, string) {
	t.Helper()
	return call(t, mode, state, store, http.MethodGet, "/api/onboarding")
}

// Feature: 下一步清單 API
//
//	Scenario: 執行中回各項狀態，沒有失敗時原因為 null
//	  Given 回覆過、一個專案、開機啟動已設、清單未收起
//	  When GET /api/onboarding
//	  Then 各欄位照現況
func Test_Controller_Get_ReportsTheChecklist(t *testing.T) {
	okStatus, ok := get(t, entity.ModeRunning, turns{HasReplied: true}, &dismissals{})
	_, failed := get(t, entity.ModeRunning, turns{Failure: "boom", FailedAgent: "claude-code"}, &dismissals{})

	wantOK := `{"ok":true,"running":true,"brain_replied":true,"brain_failure":null,"brain_profile":"claude-code","inbox_connected":false,"project_count":1,"auto_start":true,"dismissed":false}`
	wantFailed := `{"ok":true,"running":true,"brain_replied":false,"brain_failure":"boom","brain_profile":"claude-code","inbox_connected":false,"project_count":1,"auto_start":true,"dismissed":false}`
	if okStatus != http.StatusOK || ok != wantOK || failed != wantFailed {
		t.Fatalf("status %d\n%s\n%s", okStatus, ok, failed)
	}
}

// Feature: 下一步清單 API
//
//	Scenario: 設定模式各項都未完成
//	  Given 設定模式、清單未收起
//	  When GET /api/onboarding
//	  Then 全部為未完成
func Test_Controller_Get_IsEmptyOutsideRunningMode(t *testing.T) {
	status, body := get(t, entity.ModeSetup, turns{HasReplied: true}, &dismissals{})

	want := `{"ok":true,"running":false,"brain_replied":false,"brain_failure":null,"brain_profile":"","inbox_connected":false,"project_count":0,"auto_start":false,"dismissed":false}`
	if status != http.StatusOK || body != want {
		t.Fatalf("status %d body %s", status, body)
	}
}

// Feature: 下一步清單 API
//
//	Scenario: 收起狀態在每個模式都照儲存值回報（setup-wizard: Dismissal is shared across browsers）
//	  Given 儲存值為已收起
//	  When 分別在執行中與設定模式 GET /api/onboarding
//	  Then dismissed 都是 true
//
// spectra-scenario: setup-wizard / Dismissal is shared across browsers
func Test_Controller_Get_ReportsTheStoredDismissalInEveryMode(t *testing.T) {
	_, running := get(t, entity.ModeRunning, turns{}, &dismissals{dismissed: true})
	_, setup := get(t, entity.ModeSetup, turns{}, &dismissals{dismissed: true})

	if !strings.Contains(running, `"dismissed":true`) || !strings.Contains(setup, `"dismissed":true`) {
		t.Fatalf("running %s\nsetup %s", running, setup)
	}
}

// Feature: 下一步清單 API
//
//	Scenario: 讀不到收起狀態時回 500，不當成未收起
//	  Given 讀取收起狀態失敗
//	  When 分別在執行中與設定模式 GET /api/onboarding
//	  Then 兩者都是 500，內文不含內部原因
func Test_Controller_Get_FailsWhenTheDismissalCannotBeRead(t *testing.T) {
	for _, mode := range []entity.Mode{entity.ModeRunning, entity.ModeSetup} {
		status, body := get(t, mode, turns{}, &dismissals{readErr: errors.New("disk gone")})

		if status != http.StatusInternalServerError || body != `{"ok":false,"error":"讀取設定進度失敗"}` {
			t.Fatalf("%s: status %d body %s", mode, status, body)
		}
	}
}

// Feature: 收起下一步清單 API
//
//	Scenario: 收起成功、尚未完成設定與寫入失敗各回對應的狀態（setup-wizard: Dismissed checklist）
//	  Given 儲存端分別成功、回 ErrNoSettings、回其他錯誤
//	  When POST /api/onboarding/dismiss
//	  Then 依序 200、409、500；內文不含內部原因
//
// spectra-scenario: setup-wizard / Dismissed checklist
func Test_Controller_Dismiss(t *testing.T) {
	tests := []struct {
		name       string
		dismissErr error
		wantStatus int
		wantBody   string
	}{
		{name: "stored", wantStatus: http.StatusOK, wantBody: `{"ok":true}`},
		{name: "no settings", dismissErr: onboardingdomain.ErrNoSettings, wantStatus: http.StatusConflict, wantBody: `{"ok":false,"error":"尚未完成設定"}`},
		{name: "write failure", dismissErr: errors.New("disk gone"), wantStatus: http.StatusInternalServerError, wantBody: `{"ok":false,"error":"收起清單失敗"}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			store := &dismissals{dismissErr: testCase.dismissErr}

			status, body := call(t, entity.ModeRunning, turns{}, store, http.MethodPost, "/api/onboarding/dismiss")

			if status != testCase.wantStatus || body != testCase.wantBody || store.dismissCall != 1 {
				t.Fatalf("status %d body %s calls %d", status, body, store.dismissCall)
			}
		})
	}
}
