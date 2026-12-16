package status_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telebrain/controllers/handler"
	statusctrl "telebrain/controllers/status"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"

	"github.com/gofiber/fiber/v3"
)

// getStatus calls GET /api/status on a controller backed by snapshot.
func getStatus(t *testing.T, snapshot runtimedomain.Snapshot) (int, statusctrl.Response) {
	t.Helper()
	app := fiber.New()
	app.Get("/api/status", handler.ResponseHandler(statusctrl.NewController(fixedProvider{snapshot: snapshot}).Get))
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/status", nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	var body statusctrl.Response
	if err := json.Unmarshal(content, &body); err != nil {
		t.Fatalf("decode %q: %v", content, err)
	}
	return response.StatusCode, body
}

type fixedProvider struct{ snapshot runtimedomain.Snapshot }

func (provider fixedProvider) Snapshot() runtimedomain.Snapshot { return provider.snapshot }

// Feature: 狀態 API
//
//	Scenario: running 模式的狀態（go-runtime-skeleton: Running mode status and Telegram connection）
//	  Given running 模式、已運作 12 秒
//	  When GET /api/status
//	  Then 回 ok、mode running、非空 version、uptime_seconds、settings_pending_apply 與 startup_complete
func Test_Controller_Get_ReportsRunningStatus(t *testing.T) {
	status, body := getStatus(t, runtimedomain.Snapshot{Mode: entity.ModeRunning, UptimeSeconds: 12, StartupComplete: true})

	if status != http.StatusOK || !body.OK || body.Mode != entity.ModeRunning || body.UptimeSeconds != 12 || body.SettingsPendingApply || !body.StartupComplete {
		t.Fatalf("status=%d body=%+v", status, body)
	}
	if body.Version == "" || body.Reason != nil {
		t.Fatalf("body = %+v", body)
	}
}

// Feature: 狀態 API
//
//	Scenario: 手機 Mini App 的狀態：未啟用、執行中的位址、啟動失敗的原因（telegram-mini-app: Settings page section for the Mini App）
//	  Given 三種 Mini App 狀態
//	  When GET /api/status
//	  Then miniapp 帶 enabled、running、address、error；位址為空就不是執行中
//
// spectra-scenario: telegram-mini-app / Section shows the running state
func Test_Controller_Get_ReportsTheMiniAppState(t *testing.T) {
	tests := []struct {
		name   string
		status runtimedomain.MiniAppStatus
		want   statusctrl.MiniAppResponse
	}{
		{name: "off", want: statusctrl.MiniAppResponse{}},
		{name: "running", status: runtimedomain.MiniAppStatus{Enabled: true, Address: "127.0.0.1:8767"}, want: statusctrl.MiniAppResponse{Enabled: true, Running: true, Address: "127.0.0.1:8767"}},
		{name: "failed", status: runtimedomain.MiniAppStatus{Enabled: true, Error: "address in use"}, want: statusctrl.MiniAppResponse{Enabled: true, Error: "address in use"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, body := getStatus(t, runtimedomain.Snapshot{Mode: entity.ModeRunning, MiniApp: testCase.status})

			if body.MiniApp != testCase.want {
				t.Fatalf("miniapp = %+v, want %+v", body.MiniApp, testCase.want)
			}
		})
	}
}

// Feature: 狀態 API
//
//	Scenario: setup 模式帶原因
//	  Given setup 模式與原因
//	  When GET /api/status
//	  Then mode 為 setup 且 reason 為原因
func Test_Controller_Get_ReportsSetupReason(t *testing.T) {
	reason := "尚未建立設定，填好後按儲存即可"

	_, body := getStatus(t, runtimedomain.Snapshot{Mode: entity.ModeSetup, Reason: &reason})

	if body.Mode != entity.ModeSetup || body.Reason == nil || *body.Reason != reason {
		t.Fatalf("body = %+v", body)
	}
}

// Feature: 狀態 API
//
//	Scenario: 因 port 衝突進設定模式時帶出被占用的 port（setup-wizard: Port conflict in setup mode）
//	  Given 因 8765 被占用的 setup 模式
//	  When GET /api/status
//	  Then occupied_port 為 8765；沒有衝突時為 null
func Test_Controller_Get_ReportsTheOccupiedPort(t *testing.T) {
	occupied := uint16(8765)

	_, conflict := getStatus(t, runtimedomain.Snapshot{Mode: entity.ModeSetup, OccupiedPort: &occupied})
	_, plain := getStatus(t, runtimedomain.Snapshot{Mode: entity.ModeSetup})

	if conflict.OccupiedPort == nil || *conflict.OccupiedPort != 8765 || plain.OccupiedPort != nil {
		t.Fatalf("conflict = %+v, plain = %+v", conflict, plain)
	}
}
