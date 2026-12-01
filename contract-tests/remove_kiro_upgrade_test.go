package contracttests

import (
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 移除 Kiro 的升級
//
//	Scenario: 舊資料庫的大腦指向 Kiro agent，啟動後改指 claude-code（settings-sqlite-store: Migration removes Kiro data and repoints its references）
//	  Given 跑過的實例停下後改回舊狀態：providers 允許 kiro、有 Kiro Provider 與 agent、brain_agent 與一筆排程指向它、沒有移除 Kiro 的遷移紀錄
//	  When 重新啟動
//	  Then 執行中；大腦與排程指向 claude-code 且沒有舊的 model；設定裡沒有 Kiro 的 Provider 與 agent；日誌有改指與刪除筆數；對話照常回覆
//
// spectra-scenario: settings-sqlite-store / Brain and schedule pointed at a Kiro agent
func Test_Upgrade_RemovesKiro_BrainMovesToClaudeCode(t *testing.T) {
	verifies(t, "settings-sqlite-store", "Migration removes Kiro data and repoints its references")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{"claude-code"}})
	inst.Stop()
	// rewriting the schema needs the defensive mode of the shell off; a later connection reads the changed schema
	allowKiro := `PRAGMA writable_schema=ON;
UPDATE sqlite_master SET sql = replace(sql, '''agy'', ''codex''', '''agy'', ''kiro'', ''codex''') WHERE type = 'table' AND name = 'providers';`
	if output, err := exec.Command("sqlite3", "-cmd", ".dbconfig defensive off", inst.DBPath, allowKiro).CombinedOutput(); err != nil {
		t.Fatalf("allow the kiro kind: %v\n%s", err, output)
	}
	harness.ExecSQL(t, inst, `INSERT INTO providers (id, kind, name) VALUES (4, 'kiro', 'Kiro');
INSERT INTO agents (name, provider_id, model) VALUES ('kiro', 4, 'kiro-model');
UPDATE app_settings SET brain_agent = 'kiro', brain_model = 'kiro-brain-model';
INSERT INTO schedules (id, title, kind, prompt, cron, is_recurring, status, chat_id, sphere, agent_type, agent_model)
	VALUES (1, 't', 'agent', 'p', '0 0 9 * * *', 1, 'done', `+strconv.FormatInt(inst.ChatID, 10)+`, 'work', 'kiro', 'kiro-model');
DELETE FROM schema_migrations WHERE id = 1796129152;`)

	inst.Restart(ctx, t)

	config := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	if nested, ok := config["config"].(map[string]any); ok {
		config = nested
	}
	brain := readObject(t, config, "brain")
	if brain["agent"] != "claude-code" || brain["model"] != nil {
		t.Fatalf("brain = %v", brain)
	}
	if _, isKept := readObject(t, config, "agents")["kiro"]; isKept {
		t.Fatalf("the Kiro agent is still there: %v", config["agents"])
	}
	for _, entry := range readList(t, config, "providers") {
		if provider := entry.(map[string]any); provider["kind"] == "kiro" {
			t.Fatalf("a Kiro provider is still there: %v", provider)
		}
	}
	if moved := harness.ExecSQL(t, inst, `SELECT agent_type || '|' || ifnull(agent_model, 'NULL') FROM schedules WHERE id = 1;`); moved != "claude-code|NULL" {
		t.Fatalf("schedule = %q", moved)
	}
	if output := inst.ReadOutput(); !strings.Contains(output, "移除 Kiro：改指 2 筆、刪除 Provider 1 筆") {
		t.Fatalf("the output lacks the counts:\n%s", output)
	}
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
}
