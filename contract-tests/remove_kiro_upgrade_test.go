package contracttests

import (
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// wideSettings restores the wide app_settings table of the versions before key-value settings from the key-value rows,
// for the settings the instance needs to run again.
const wideSettings = `CREATE TABLE app_settings_wide (
	id INTEGER PRIMARY KEY CHECK (id = 1), chat_token TEXT NOT NULL DEFAULT '', chat_group_id INTEGER NOT NULL DEFAULT 0,
	chat_admin_id INTEGER NOT NULL DEFAULT 0, chat_home_thread_id INTEGER, mcp_host TEXT NOT NULL DEFAULT '127.0.0.1',
	mcp_port INTEGER NOT NULL DEFAULT 8765, mcp_token TEXT NOT NULL DEFAULT '', brain_agent TEXT NOT NULL DEFAULT 'claude-code',
	brain_model TEXT, brain_effort TEXT, brain_briefing TEXT, operator_salutation TEXT,
	brain_session_reset_after_hours INTEGER NOT NULL DEFAULT 6, brain_doc_download_retention_hours INTEGER NOT NULL DEFAULT 168,
	scheduler_poll_interval_seconds INTEGER NOT NULL DEFAULT 30, scheduler_max_lateness_minutes INTEGER NOT NULL DEFAULT 30,
	inbox_digest_times_json TEXT NOT NULL DEFAULT '["12:30","20:00"]', inbox_raw_retention_days INTEGER NOT NULL DEFAULT 30,
	inbox_summary_retention_days INTEGER NOT NULL DEFAULT 60, inbox_processed_retention_days INTEGER NOT NULL DEFAULT 7,
	heartbeat_enabled INTEGER NOT NULL DEFAULT 0, heartbeat_interval_minutes INTEGER NOT NULL DEFAULT 30, heartbeat_active_hours TEXT,
	inbox_user_client_configured INTEGER NOT NULL DEFAULT 0, inbox_user_client_api_id INTEGER,
	inbox_user_client_api_hash TEXT NOT NULL DEFAULT '', inbox_advice_enabled INTEGER NOT NULL DEFAULT 0,
	onboarding_checklist_dismissed INTEGER NOT NULL DEFAULT 0);
INSERT INTO app_settings_wide (id) VALUES (1);
UPDATE app_settings_wide SET chat_token = (SELECT json_extract(value, '$') FROM app_settings WHERE key = 'chat.token');
UPDATE app_settings_wide SET chat_group_id = (SELECT json_extract(value, '$') FROM app_settings WHERE key = 'chat.group_id');
UPDATE app_settings_wide SET chat_admin_id = (SELECT json_extract(value, '$') FROM app_settings WHERE key = 'chat.admin_id');
UPDATE app_settings_wide SET mcp_port = (SELECT json_extract(value, '$') FROM app_settings WHERE key = 'mcp.port');
UPDATE app_settings_wide SET mcp_token = (SELECT json_extract(value, '$') FROM app_settings WHERE key = 'mcp.token');
UPDATE app_settings_wide SET brain_agent = (SELECT json_extract(value, '$') FROM app_settings WHERE key = 'brain.agent');
DROP TABLE app_settings;
ALTER TABLE app_settings_wide RENAME TO app_settings;
DELETE FROM schema_migrations WHERE id = 1796173624;`

// Feature: 移除 Kiro 的升級
//
//	Scenario: 舊資料庫的大腦指向 Kiro agent，啟動後改指 claude-code（settings-sqlite-store: Migration removes Kiro data and repoints its references）
//	  Given 跑過的實例停下後改回舊狀態：app_settings 是寬表、providers 允許 kiro、有 Kiro Provider 與 agent、brain_agent 與一筆排程指向它、沒有 agent_projects、仍有 sessions.project_id 與 projects.system_prompt、沒有移除 Kiro、key-value、agent 家與拿掉專案綁定的遷移紀錄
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
	harness.ExecSQL(t, inst, wideSettings)
	harness.ExecSQL(t, inst, `INSERT INTO providers (id, kind, name) VALUES (4, 'kiro', 'Kiro');
INSERT INTO agents (name, provider_id, model) VALUES ('kiro', 4, 'kiro-model');
UPDATE app_settings SET brain_agent = 'kiro', brain_model = 'kiro-brain-model';
INSERT INTO schedules (id, title, kind, prompt, cron, is_recurring, status, chat_id, sphere, agent_type, agent_model)
	VALUES (1, 't', 'agent', 'p', '0 0 9 * * *', 1, 'done', `+strconv.FormatInt(inst.ChatID, 10)+`, 'work', 'kiro', 'kiro-model');
DROP TABLE agent_projects;
ALTER TABLE sessions ADD COLUMN project_id INTEGER;
ALTER TABLE projects ADD COLUMN system_prompt TEXT;
DELETE FROM schema_migrations WHERE id IN (1796129152, 1796306460, 1796312000);`)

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
