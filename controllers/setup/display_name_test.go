package setup_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	settingsquery "telebrain/application/settings/query"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	setupctrl "telebrain/controllers/setup"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v3"
)

// Feature: 助理顯示名稱
//
//	Scenario: 不支援的 profile 錯誤用顯示名稱（assistant-display-name: Operator-facing text uses the display name）
//	  Given 顯示名稱「小美」
//	  When 檢查一個不能當助理的 profile
//	  Then 回「不支援的小美 profile：gemini」
func Test_Controller_DisplayName_InTheProfileError(t *testing.T) {
	config := settingsdomain.NewFirstRunConfig()
	config.Brain.DisplayName = "小美"
	settings := &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
	probe := &probeFake{failures: map[settingsdomain.ProfileName]error{"gemini": fmt.Errorf("%w: %q", settingsdomain.ErrUnknownBrainProfile, "gemini")}}
	controller := setupctrl.NewController(nil, settingsquery.NewGetBrainHandshake(probe), nil, nil, nil, settingsquery.NewGetAssistantName(settings), nil)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Post("/agents/check", handler.BodyHandler(controller.Check, handler.WithUnmarshalMessage("請求無法解析")))
	request := httptest.NewRequest(http.MethodPost, "/agents/check", strings.NewReader(`{"profile":"gemini"}`))
	request.Header.Set("Content-Type", "application/json")

	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)

	if response.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "不支援的小美 profile：gemini") {
		t.Fatalf("%d %s", response.StatusCode, body)
	}
}
