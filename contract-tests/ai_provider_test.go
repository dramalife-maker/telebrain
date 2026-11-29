package contracttests

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// secretLogName is in the log path of the second provider and nowhere else but in its environment.
const secretLogName = "only-in-the-environment"

// secondProvider makes agent a2 run on its own provider, which learns where to log only from its environment.
func secondProvider(secondary *harness.FakeAgent) func(config map[string]any) {
	return func(config map[string]any) {
		id := harness.AddProvider(config, "claude-code", "Claude Code (2)", secondary)
		providers, _ := config["providers"].([]any)
		provider, _ := providers[len(providers)-1].(map[string]any)
		provider["args"] = []any{"--script", secondary.ScriptPath}
		provider["env"] = map[string]any{"FAKEAGENT_LOG": secondary.LogPath}
		agents, _ := config["agents"].(map[string]any)
		a2, _ := agents["a2"].(map[string]any)
		a2["provider_id"] = id
	}
}

// Feature: AI Provider
//
//	Scenario: Provider 的環境變數傳進它啟動的 agent，值不出現在設定 API 與執行檔輸出（settings-sqlite-store: Provider environment variables are secrets）
//	  Given a2 使用第二個 Provider，它的參數沒有記錄檔位置，位置只在環境變數裡
//	  When 在話題切到 a2 並傳訊息，讀回設定後原樣存回、套用，再傳一則
//	  Then 假 agent 兩次都寫進該記錄檔；GET 的值是遮罩；執行檔輸出沒有該值
func Test_Provider_Environment_ReachesTheAgentProcess(t *testing.T) {
	verifies(t, "settings-sqlite-store", "AI Providers hold how a tool is launched")
	verifies(t, "settings-sqlite-store", "Provider environment variables are secrets")
	secondary := harness.NewFakeAgent(t, t.TempDir())
	secondary.LogPath = filepath.Join(t.TempDir(), secretLogName+".jsonl")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{"a1", "a2"}, MutateConfig: secondProvider(secondary)})
	rules := harness.Script{Rules: []harness.Rule{{Match: summaryMarker, Actions: []harness.Action{{Reply: "摘要"}}}, pingRule()}}
	inst.Agent.SetScript(t, rules)
	secondary.SetScript(t, rules)

	converse(t, inst, firstTopic, "ping")
	commandReply(t, inst, firstTopic, "/agent a2")
	converse(t, inst, firstTopic, "ping again")
	before := len(secondary.ListPrompts())

	config := loadConfigObject(ctx, t, inst)
	providers := readList(t, config, "providers")
	last, _ := providers[len(providers)-1].(map[string]any)
	if env := readObject(t, last, "env"); env["FAKEAGENT_LOG"] != "__KEEP__" {
		t.Fatalf("env = %v", env)
	}
	encoded, err := json.Marshal(config)
	if err != nil || strings.Contains(string(encoded), secretLogName) {
		t.Fatalf("the config carries a value: %s %v", encoded, err)
	}
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/config", config)
	inst.Restart(ctx, t)
	converse(t, inst, firstTopic, "ping after restart")

	if before == 0 || len(secondary.ListPrompts()) <= before {
		t.Fatalf("prompts of the second provider: %d then %d", before, len(secondary.ListPrompts()))
	}
	if output := inst.ReadOutput(); strings.Contains(output, secretLogName) {
		t.Fatalf("the output carries a value: %s", output)
	}
}

// Feature: AI Provider
//
//	Scenario: 舊格式的存檔被拒（settings-sqlite-store: Settings API carries providers）
//	  Given 執行中的實例
//	  When 以帶 command、args 或 profile 的 agent 存檔
//	  Then 400 且指出未知欄位；設定不變
func Test_Provider_OldAgentShape_IsRejected(t *testing.T) {
	verifies(t, "settings-sqlite-store", "Settings API carries providers")
	ctx, inst := startInstance(t)
	before := loadConfigObject(ctx, t, inst)
	for _, field := range []string{"command", "args", "profile"} {
		config := loadConfigObject(ctx, t, inst)
		agent := readObject(t, readObject(t, config, "agents"), "fake")
		agent[field] = "x"

		response := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", config)

		if response.Status != http.StatusBadRequest || !strings.Contains(string(response.Body), "unknown field `"+field+"`") {
			t.Fatalf("%s: %d %s", field, response.Status, response.Body)
		}
	}
	after, errAfter := json.Marshal(loadConfigObject(ctx, t, inst))
	want, errWant := json.Marshal(before)
	if errAfter != nil || errWant != nil || string(after) != string(want) {
		t.Fatalf("settings changed: %s", after)
	}
}
