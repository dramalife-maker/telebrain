package setup_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	settingsquery "telebrain/application/settings/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	setupctrl "telebrain/controllers/setup"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v3"
)

// probeFake answers the detection with fixed profiles and the handshake from failures by profile.
type probeFake struct {
	failures map[settingsdomain.ProfileName]error
	checked  []settingsdomain.ProfileName
}

func (probe *probeFake) Detect(context.Context) []settingsdomain.BrainProfile {
	return []settingsdomain.BrainProfile{
		{Profile: settingsdomain.ProfileClaudeCode, Command: "claude-agent-acp", Installed: true, SupportsInbox: true},
		{Profile: settingsdomain.ProfileKiro, Command: "kiro-cli"},
	}
}

func (probe *probeFake) Handshake(_ context.Context, profile settingsdomain.ProfileName) error {
	probe.checked = append(probe.checked, profile)
	return probe.failures[profile]
}

func call(t *testing.T, probe *probeFake, method, path, body string) (int, string) {
	t.Helper()
	controller := setupctrl.NewController(settingsquery.NewListBrainProfiles(probe), settingsquery.NewGetBrainHandshake(probe), nil, nil, nil)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/agents", handler.ResponseHandler(controller.List))
	app.Post("/agents/check", handler.BodyHandler(controller.Check, handler.WithUnmarshalMessage("請求無法解析")))
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// Feature: 大腦偵測 API
//
//	Scenario: GET 回傳每個 profile 的指令、安裝狀態與收件匣支援（setup-wizard-brain-step: Brain profile detection API）
//	  Given 偵測到已安裝的 claude-code 與未安裝的 kiro
//	  When GET agents
//	  Then 200，JSON 含 ok 與兩筆 profile／command／installed／inbox_supported
func Test_Controller_List_ReturnsProfiles(t *testing.T) {
	status, body := call(t, &probeFake{}, http.MethodGet, "/agents", "")

	want := `{"ok":true,"agents":[{"profile":"claude-code","command":"claude-agent-acp","installed":true,"inbox_supported":true},{"profile":"kiro","command":"kiro-cli","installed":false,"inbox_supported":false}]}`
	if status != http.StatusOK || body != want {
		t.Fatalf("status %d body %s", status, body)
	}
}

// Feature: 大腦握手 API
//
//	Scenario: 成功回 passed true；失敗回 passed false 與原因；未知 profile 與缺 profile 回 400（setup-wizard-brain-step: Brain handshake API）
//	  Given claude-code 握手成功、codex 握手失敗、gemini 不是大腦 profile
//	  When POST agents/check
//	  Then 依序回 200 passed、200 失敗原因、400、400；缺 profile 時沒有做握手
func Test_Controller_Check_ReportsTheHandshake(t *testing.T) {
	probe := &probeFake{failures: map[settingsdomain.ProfileName]error{
		settingsdomain.ProfileCodex: errors.New("握手失敗：codex --version: exit status 1"),
		"gemini":                    fmt.Errorf("%w: %q", settingsdomain.ErrUnknownBrainProfile, "gemini"),
	}}

	okStatus, okBody := call(t, probe, http.MethodPost, "/agents/check", `{"profile":"claude-code"}`)
	failStatus, failBody := call(t, probe, http.MethodPost, "/agents/check", `{"profile":"codex"}`)
	unknownStatus, unknownBody := call(t, probe, http.MethodPost, "/agents/check", `{"profile":"gemini"}`)
	checked := len(probe.checked)
	missingStatus, _ := call(t, probe, http.MethodPost, "/agents/check", `{}`)

	if okStatus != http.StatusOK || okBody != `{"ok":true,"passed":true,"reason":null}` {
		t.Fatalf("success: %d %s", okStatus, okBody)
	}
	if failStatus != http.StatusOK || failBody != `{"ok":true,"passed":false,"reason":"握手失敗：codex --version: exit status 1"}` {
		t.Fatalf("failure: %d %s", failStatus, failBody)
	}
	if unknownStatus != http.StatusBadRequest || !strings.Contains(unknownBody, "gemini") {
		t.Fatalf("unknown: %d %s", unknownStatus, unknownBody)
	}
	if missingStatus != http.StatusBadRequest || len(probe.checked) != checked {
		t.Fatalf("missing profile: %d, handshakes %v", missingStatus, probe.checked)
	}
}
