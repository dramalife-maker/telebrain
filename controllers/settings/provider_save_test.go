package settings_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"telebrain/application/settings/command"
	"telebrain/application/settings/query"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/controllers/middleware"
	settingsctrl "telebrain/controllers/settings"
	"telebrain/controllers/settings/dto"
	statusctrl "telebrain/controllers/status"
	"telebrain/database/repository"
	settingsdomain "telebrain/domain/settings"
	"telebrain/routers"

	"github.com/gofiber/fiber/v3"

	"pkg/rdbms"
)

// newStoredApp is the console on a temporary database that holds providers A (id 6) and B (id 7), each with a
// variable and an agent; it returns the app and a reader of the stored settings.
func newStoredApp(t *testing.T) (*fiber.App, func() settingsdomain.Config) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "settings.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	stored := repository.NewSettingsRepository(db)
	controller := settingsctrl.NewController(query.NewGetConfig(stored), command.NewSaveConfig(stored, fakeRuntime{}), command.NewApplyConfig(fakeApplier{}), nil)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	routers.NewConsole(controller, statusctrl.NewController(fixedProvider{}), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, routers.Extras{}, fixedProvider{}).Register(app)
	if status, body := sendJSON[dto.OKResponse](t, app, http.MethodPut, "/settings/api/config", savedProviders(
		`{"id":6,"kind":"codex","name":"A","command":"codex-a","env":{"CODEX_HOME":"home-a"}}`,
		`{"id":7,"kind":"codex","name":"B","command":"codex-b","env":{"CODEX_HOME":"home-b"}}`,
		`"claude-code":{"provider_id":1},"first":{"provider_id":6},"second":{"provider_id":7}`)); status != http.StatusOK || !body.OK {
		t.Fatalf("seed: %d %+v", status, body)
	}
	return app, func() settingsdomain.Config {
		t.Helper()
		result, err := stored.Load(ctx)
		if err != nil || result.State != settingsdomain.LoadStateLoaded {
			t.Fatalf("Load = %+v %v", result, err)
		}
		return result.Config
	}
}

// savedProviders is a settings body with the default Claude Code provider, the two given providers and agents.
func savedProviders(first, second, agents string) string {
	return `{"chat":{"token":"123456:ABCDEFGH","allowed":{"1001":{"user_ids":[1001]}},"group_id":1001,"admin_id":1001},` +
		`"mcp":{"port":9100,"token":"__KEEP__"},"brain":{},` +
		`"providers":[{"id":1,"kind":"claude-code","name":"Claude Code"},` + first + `,` + second + `],"agents":{` + agents + `}}`
}

// providerLines describes the stored providers other than the first one.
func providerLines(config settingsdomain.Config) []string {
	var lines []string
	for _, provider := range config.Providers {
		if provider.ID != 1 {
			lines = append(lines, strings.Join([]string{string(rune('0' + provider.ID)), provider.Name, provider.Command, provider.Env["CODEX_HOME"]}, "|"))
		}
	}
	return lines
}

const keptAgents = `"claude-code":{"provider_id":1},"first":{"provider_id":6},"second":{"provider_id":7}`

// Feature: Provider 存檔
//
//	Scenario: 同一次存檔互換兩個 Provider 的名稱（settings-sqlite-store: Provider saves never fail with a server error）
//	  Given 存著 A（id 6）與 B（id 7），各有指令與環境變數
//	  When 把 id 6 改名 B、id 7 改名 A，環境變數送遮罩
//	  Then 200；兩個名稱互換，指令、環境變數的值與 agent 的引用仍跟著 id
//
// spectra-scenario: settings-sqlite-store / Swap two provider names
func Test_Controller_Put_SwapsTwoProviderNames(t *testing.T) {
	app, load := newStoredApp(t)

	status, body := sendJSON[dto.ErrorsResponse](t, app, http.MethodPut, "/settings/api/config", savedProviders(
		`{"id":6,"kind":"codex","name":"B","command":"codex-a","env":{"CODEX_HOME":"__KEEP__"}}`,
		`{"id":7,"kind":"codex","name":"A","command":"codex-b","env":{"CODEX_HOME":"__KEEP__"}}`, keptAgents))

	if status != http.StatusOK || !body.OK {
		t.Fatalf("status %d body %+v", status, body)
	}
	config := load()
	if want := []string{"6|B|codex-a|home-a", "7|A|codex-b|home-b"}; !reflect.DeepEqual(providerLines(config), want) {
		t.Fatalf("providers = %v", providerLines(config))
	}
	if config.Agents["first"].ProviderID != 6 || config.Agents["second"].ProviderID != 7 {
		t.Fatalf("agents = %+v", config.Agents)
	}
}

// Feature: Provider 存檔
//
//	Scenario: 改用新的 id 並沿用名稱，或沿用被移除者的名稱（settings-sqlite-store: Provider saves never fail with a server error）
//	  Given 存著 A（id 6）與 B（id 7）
//	  When 一次把 A 換成 id 8、B 改名成剛空出的名稱以外的新名稱；再一次移除一個並讓另一個接手它的名稱
//	  Then 都回 200，存下的 Provider 與送出的相同
func Test_Controller_Put_ReusesTheNameOfARemovedProvider(t *testing.T) {
	app, load := newStoredApp(t)

	status, body := sendJSON[dto.ErrorsResponse](t, app, http.MethodPut, "/settings/api/config", savedProviders(
		`{"id":8,"kind":"codex","name":"A","command":"codex-new"}`, `{"id":7,"kind":"codex","name":"B"}`,
		`"claude-code":{"provider_id":1},"first":{"provider_id":8},"second":{"provider_id":7}`))
	if status != http.StatusOK || !body.OK {
		t.Fatalf("new id with a kept name: %d %+v", status, body)
	}
	if want := []string{"7|B||", "8|A|codex-new|"}; !reflect.DeepEqual(providerLines(load()), want) {
		t.Fatalf("providers = %v", providerLines(load()))
	}

	status, body = sendJSON[dto.ErrorsResponse](t, app, http.MethodPut, "/settings/api/config", savedProviders(
		`{"id":7,"kind":"codex","name":"A"}`, `{"id":9,"kind":"codex","name":"B"}`,
		`"claude-code":{"provider_id":1},"first":{"provider_id":7},"second":{"provider_id":9}`))
	if status != http.StatusOK || !body.OK {
		t.Fatalf("a name taken over: %d %+v", status, body)
	}
	if want := []string{"7|A||", "9|B||"}; !reflect.DeepEqual(providerLines(load()), want) {
		t.Fatalf("providers = %v", providerLines(load()))
	}
}

// Feature: Provider 存檔
//
//	Scenario: 名稱重複、id 重複、agent 指到不存在的 id 都回 400，資料不變（settings-sqlite-store: Provider saves never fail with a server error）
//	  Given 存著 A（id 6）與 B（id 7）
//	  When 各以一種錯誤存檔
//	  Then 400，欄位錯誤點名問題；存下的設定與之前相同
//
// spectra-scenario: settings-sqlite-store / Duplicate names in one save
func Test_Controller_Put_RejectsBadProviders_WithoutStoring(t *testing.T) {
	const a, b = `{"id":6,"kind":"codex","name":"A"}`, `{"id":7,"kind":"codex","name":"B"}`
	for name, testCase := range map[string]struct {
		body, field, text string
	}{
		"two providers with one name":  {savedProviders(`{"id":6,"kind":"codex","name":"Claude Code"}`, b, keptAgents), "providers", `名稱 "Claude Code" 重複`},
		"names that differ in spacing": {savedProviders(a, `{"id":7,"kind":"codex","name":" A "}`, keptAgents), "providers", `名稱 "A" 重複`},
		"two providers with one id":    {savedProviders(a, `{"id":6,"kind":"codex","name":"B"}`, `"claude-code":{"provider_id":1}`), "providers", "id 6 重複"},
		"agent of a missing id":        {savedProviders(a, b, `"claude-code":{"provider_id":1},"first":{"provider_id":99}`), "agents", "不存在的 AI Provider（id 99）"},
		"agent of a removed provider":  {savedProviders(a, `{"id":9,"kind":"codex","name":"B"}`, keptAgents), "agents", "不存在的 AI Provider（id 7）"},
	} {
		t.Run(name, func(t *testing.T) {
			app, load := newStoredApp(t)
			before := load()

			status, body := sendJSON[dto.ErrorsResponse](t, app, http.MethodPut, "/settings/api/config", testCase.body)

			if status != http.StatusBadRequest || body.OK || len(body.Errors) != 1 || body.Errors[0].Field != testCase.field || !strings.Contains(body.Errors[0].Message, testCase.text) {
				t.Fatalf("status %d body %+v", status, body)
			}
			if after := load(); !reflect.DeepEqual(after, before) {
				t.Fatalf("stored settings changed:\n%+v\n%+v", before, after)
			}
		})
	}
}

// Feature: Provider 存檔
//
//	Scenario: kind 是 kiro 的 Provider 被拒（go-agent-backends: Kiro is not a supported profile）
//	  Given 存好的設定
//	  When 存檔時帶一筆 kind 為 kiro 的 Provider
//	  Then 400，訊息是 unknown variant 並依序列出 claude-code、cursor、agy、codex；存下的設定與之前相同
//
// spectra-scenario: go-agent-backends / Saving a Kiro provider
func Test_Controller_Put_RejectsAKiroProvider(t *testing.T) {
	app, load := newStoredApp(t)
	before := load()

	status, body := sendJSON[map[string]any](t, app, http.MethodPut, "/settings/api/config", savedProviders(`{"id":6,"kind":"kiro","name":"K"}`, `{"id":7,"kind":"codex","name":"B"}`, keptAgents))

	if want := "unknown variant `kiro`, expected one of `claude-code`, `cursor`, `agy`, `codex`"; status != http.StatusBadRequest || !strings.Contains(fmt.Sprint(body), want) {
		t.Fatalf("status %d body %v", status, body)
	}
	if after := load(); !reflect.DeepEqual(after, before) {
		t.Fatalf("stored settings changed:\n%+v\n%+v", before, after)
	}
}
