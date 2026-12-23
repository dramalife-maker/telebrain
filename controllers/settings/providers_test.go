package settings_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"telebrain/controllers/settings/dto"
)

const providerConfigJSON = `{
  "chat": {"token": "123456:ABCDEFGH", "allowed": {"1001": {"user_ids": [1001]}}, "group_id": 1001, "admin_id": 1001},
  "mcp": {"port": 9100, "token": "__KEEP__"},
  "brain": {},
  "providers": [{"id": 1, "kind": "claude-code", "name": "Claude Code", "env": {"ANTHROPIC_API_KEY": "sk-from-console"}}],
  "agents": {"claude-code": {"provider_id": 1}}
}`

// Feature: 設定 API
//
//	Scenario: providers 隨設定回傳，環境變數只有名稱和遮罩值，agent 只有引用欄位（settings-sqlite-store: Settings API carries providers、Provider environment variables are secrets）
//	  Given 以 API 存下帶環境變數的 Provider
//	  When GET，再把回傳的內容原樣 PUT 回去
//	  Then 回應沒有值；providers 與 agents 的欄位如規格；存回後原值還在
//
// spectra-scenario: settings-sqlite-store / Value masked on read
// spectra-scenario: settings-sqlite-store / Agent without launch fields
func Test_Controller_Providers_AreMaskedAndKept(t *testing.T) {
	app, repository := newTestAppWithRepository(fakeApplier{})
	putStatus, _ := sendJSON[dto.OKResponse](t, app, http.MethodPut, "/settings/api/config", providerConfigJSON)

	getStatus, raw := sendJSON[map[string]json.RawMessage](t, app, http.MethodGet, "/settings/api/config", "")
	var config map[string]json.RawMessage
	if err := json.Unmarshal(raw["config"], &config); err != nil {
		t.Fatal(err)
	}
	backStatus, _ := sendJSON[dto.OKResponse](t, app, http.MethodPut, "/settings/api/config", string(raw["config"]))

	if putStatus != http.StatusOK || getStatus != http.StatusOK || backStatus != http.StatusOK {
		t.Fatalf("statuses %d %d %d", putStatus, getStatus, backStatus)
	}
	wantProviders := `[{"id":1,"kind":"claude-code","name":"Claude Code","command":"","args":null,"env":{"ANTHROPIC_API_KEY":"__KEEP__"},"config_dir":""}]`
	wantAgents := `{"claude-code":{"provider_id":1,"model":null,"effort":null,"good_at":"","enabled":true}}`
	if string(config["providers"]) != wantProviders || string(config["agents"]) != wantAgents {
		t.Fatalf("providers %s agents %s", config["providers"], config["agents"])
	}
	if strings.Contains(string(raw["config"])+string(raw["secret_hints"]), "from-console") {
		t.Fatalf("a value is returned: %s %s", raw["config"], raw["secret_hints"])
	}
	if got := repository.result.Config.Providers[0].Env["ANTHROPIC_API_KEY"]; got != "sk-from-console" {
		t.Fatalf("stored value = %q", got)
	}
}

// Feature: 設定 API
//
//	Scenario: 舊的 agent 形狀被拒（settings-sqlite-store: Settings API carries providers）
//	  Given 帶 command 的 agent
//	  When PUT
//	  Then 400，訊息是未知欄位；沒有寫入
//
// spectra-scenario: settings-sqlite-store / Old agent shape rejected
func Test_Controller_Put_RejectsTheOldAgentShape(t *testing.T) {
	app, repository := newTestAppWithRepository(fakeApplier{})
	old := strings.Replace(providerConfigJSON, `{"provider_id": 1}`, `{"provider_id": 1, "command": "x"}`, 1)

	status, body := sendJSON[dto.ErrorsResponse](t, app, http.MethodPut, "/settings/api/config", old)

	if status != http.StatusBadRequest || len(body.Errors) != 1 || !strings.Contains(body.Errors[0].Message, "unknown field `command`") || len(repository.result.Config.Agents) != 0 {
		t.Fatalf("status %d body %+v", status, body)
	}
	if strings.Contains(body.Errors[0].Message, "from-console") {
		t.Fatalf("the error carries a value: %s", body.Errors[0].Message)
	}
}
