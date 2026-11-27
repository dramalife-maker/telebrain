package onboarding_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	onboardingquery "telebrain/application/onboarding/query"
	userclientquery "telebrain/application/userclient/query"
	"telebrain/controllers/handler"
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

func get(t *testing.T, mode entity.Mode, state turns) (int, string) {
	t.Helper()
	checklist := onboardingquery.NewGetChecklist(storedSettings{}, state, connectedAccount{}, oneProject{}, startsAtLogin{})
	app := fiber.New()
	app.Get("/api/onboarding", handler.ResponseHandler(onboardingctrl.NewController(checklist, fixedMode(mode)).Get))
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/onboarding", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

// Feature: 下一步清單 API
//
//	Scenario: 執行中回各項狀態，沒有失敗時原因為 null
//	  Given 回覆過、一個專案、開機啟動已設
//	  When GET /api/onboarding
//	  Then 各欄位照現況
func Test_Controller_Get_ReportsTheChecklist(t *testing.T) {
	okStatus, ok := get(t, entity.ModeRunning, turns{HasReplied: true})
	_, failed := get(t, entity.ModeRunning, turns{Failure: "boom", FailedAgent: "claude-code"})

	wantOK := `{"ok":true,"running":true,"brain_replied":true,"brain_failure":null,"brain_profile":"claude-code","inbox_connected":false,"project_count":1,"auto_start":true}`
	wantFailed := `{"ok":true,"running":true,"brain_replied":false,"brain_failure":"boom","brain_profile":"claude-code","inbox_connected":false,"project_count":1,"auto_start":true}`
	if okStatus != http.StatusOK || ok != wantOK || failed != wantFailed {
		t.Fatalf("status %d\n%s\n%s", okStatus, ok, failed)
	}
}

// Feature: 下一步清單 API
//
//	Scenario: 設定模式各項都未完成
//	  Given 設定模式
//	  When GET /api/onboarding
//	  Then 全部為未完成
func Test_Controller_Get_IsEmptyOutsideRunningMode(t *testing.T) {
	status, body := get(t, entity.ModeSetup, turns{HasReplied: true})

	want := `{"ok":true,"running":false,"brain_replied":false,"brain_failure":null,"brain_profile":"","inbox_connected":false,"project_count":0,"auto_start":false}`
	if status != http.StatusOK || body != want {
		t.Fatalf("status %d body %s", status, body)
	}
}
