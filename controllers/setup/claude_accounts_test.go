package setup_test

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	settingsquery "telebrain/application/settings/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	setupctrl "telebrain/controllers/setup"
	settingsdomain "telebrain/domain/settings"
)

type accountsFake []settingsdomain.ClaudeAccount

func (fake accountsFake) ClaudeAccounts(context.Context) ([]settingsdomain.ClaudeAccount, error) {
	return fake, nil
}

// Feature: Claude 帳號狀態 API
//
//	Scenario: GET 回傳每個 claude-code Provider 的 state、email、plan（claude-account-dir: Account state API）
//	  Given 一個已登入的 Provider
//	  When GET claude-accounts
//	  Then 回應只有 provider_id、state、email、plan
func Test_Controller_ClaudeAccounts(t *testing.T) {
	reader := accountsFake{{ProviderID: 2, State: settingsdomain.ClaudeSignedIn, Email: "work@example.com", Plan: "max"}}
	controller := setupctrl.NewController(nil, nil, nil, nil, nil, nil, settingsquery.NewListClaudeAccounts(reader))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/claude-accounts", handler.ResponseHandler(controller.ClaudeAccounts))

	response, err := app.Test(httptest.NewRequest("GET", "/claude-accounts", strings.NewReader("")), fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	const want = `{"ok":true,"accounts":[{"provider_id":2,"state":"signed_in","email":"work@example.com","plan":"max"}]}`
	if response.StatusCode != 200 || strings.TrimSpace(string(content)) != want {
		t.Fatalf("status %d body %s", response.StatusCode, content)
	}
}
