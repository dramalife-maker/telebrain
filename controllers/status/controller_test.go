package status_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	statusctrl "telebrain/controllers/status"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"

	"github.com/gofiber/fiber/v2"
)

type fixedProvider struct{ snapshot runtimedomain.Snapshot }

func (provider fixedProvider) Snapshot() runtimedomain.Snapshot { return provider.snapshot }

// Feature: 狀態 API
//
//	Scenario: running 模式的狀態（go-runtime-skeleton: Running mode status and Telegram connection）
//	  Given running 模式、已運作 12 秒
//	  When GET /api/status
//	  Then 回 ok、mode running、非空 version、uptime_seconds 與 settings_pending_apply
func Test_Controller_Get_ReportsRunningStatus(t *testing.T) {
	controller := statusctrl.NewController(fixedProvider{snapshot: runtimedomain.Snapshot{Mode: entity.ModeRunning, UptimeSeconds: 12}})
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/api/status", controller.Get)

	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	var body map[string]any

	if err := json.Unmarshal(content, &body); err != nil {
		t.Fatalf("decode %q: %v", content, err)
	}
	if response.StatusCode != http.StatusOK || body["ok"] != true || body["mode"] != "running" || body["uptime_seconds"] != float64(12) {
		t.Fatalf("status=%d body=%v", response.StatusCode, body)
	}
	if version, _ := body["version"].(string); version == "" {
		t.Fatalf("version is empty: %v", body)
	}
	if pending, hasPending := body["settings_pending_apply"]; !hasPending || pending != false {
		t.Fatalf("settings_pending_apply = %v", pending)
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
	controller := statusctrl.NewController(fixedProvider{snapshot: runtimedomain.Snapshot{Mode: entity.ModeSetup, Reason: &reason}})
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/api/status", controller.Get)

	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body map[string]any

	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["mode"] != "setup" || body["reason"] != reason {
		t.Fatalf("body = %v", body)
	}
}
