package repository

import (
	"context"
	"slices"
	"testing"

	settingsdomain "telebrain/domain/settings"
)

func textPointer(value string) *string { return &value }

func readStrings(t *testing.T, repository *SettingsRepository, query string) []string {
	t.Helper()
	var rows []string
	if err := repository.db.Raw(query).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func execStatements(t *testing.T, repository *SettingsRepository, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if err := repository.db.Exec(statement).Error; err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

func saveAndLoad(ctx context.Context, t *testing.T, repository *SettingsRepository, config settingsdomain.Config) settingsdomain.Config {
	t.Helper()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatalf("Save: %v", err)
	}
	result, err := repository.Load(ctx)
	if err != nil || result.State != settingsdomain.LoadStateLoaded {
		t.Fatalf("Load: %v, %+v", err, result)
	}
	return result.Config
}

const agentIdentities = `SELECT a.id || '|' || a.name || '|' || a.home_dir || '|' || ifnull(group_concat(m.project_id), '-')
	FROM agents a LEFT JOIN agent_projects m ON m.agent_id = a.id GROUP BY a.id ORDER BY a.id`

// agentReferences lists every stored text that names an agent.
const agentReferences = `SELECT 'brain:' || json_extract(value, '$') FROM app_settings WHERE key = 'brain.agent'
	UNION ALL SELECT 'schedule:' || agent_type FROM schedules
	UNION ALL SELECT 'followup:' || agent_type FROM followups
	UNION ALL SELECT 'advice:' || agent FROM inbox_advice_sessions
	UNION ALL SELECT 'session:' || ifnull(agent, '-') FROM sessions`

func seedAgentReferences(t *testing.T, repository *SettingsRepository, name string) {
	t.Helper()
	execStatements(t, repository,
		`INSERT INTO schedules (title, kind, prompt, cron, is_recurring, chat_id, sphere, agent_type) VALUES ('s', 'agent', 'p', '0 9 * * *', 1, 1, 'work', '`+name+`')`,
		`INSERT INTO followups (title, prompt, chat_id, agent_type, next_run) VALUES ('f', 'p', 1, '`+name+`', '2026-12-03 09:00:00+08:00')`,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, source_thread_key, status, home_chat_id, input_snapshot, sent_at, sent_message_id, created_at, updated_at)
			VALUES (1, 10, '', 'sent', 1, 'x', '2026-12-03 09:00:00+08:00', 900, '2026-12-03 09:00:00+08:00', '2026-12-03 09:00:00+08:00')`,
		`INSERT INTO inbox_advice_sessions (advice_id, agent, acp_session_id) VALUES (1, '`+name+`', 's')`,
		`INSERT INTO sessions (chat_id, thread_id, agent_session_id, agent) VALUES (1001, NULL, 'a', '`+name+`')`,
	)
}

// Feature: 設定儲存
//
//	Scenario: 改名保留編號、家與可存取專案，並更新所有名稱引用（go-session-storage: Saving settings preserves unchanged agents）
//	  Given 編號 7 的 test 有自訂家與可存取專案；大腦 agent、排程、追蹤事項、建議紀錄、session 都指向 test
//	  When 以編號 7、名稱 測試助手 儲存（沒帶家與專案，大腦仍寫 test）
//	  Then 編號、家、專案不變，所有引用都是 測試助手
//
// spectra-scenario: go-session-storage / Renaming keeps identity and references
func Test_SettingsRepository_Save_RenamedAgent_KeepsIdentityAndReferences(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	config.Agents = map[string]settingsdomain.AgentConfig{"test": {ProviderID: 1, Enabled: true}}
	config.Brain.Agent = "test"
	saveAndLoad(ctx, t, repository, config)
	execStatements(t, repository,
		`UPDATE agents SET id = 7, home_dir = 'C:\work\test'`,
		`INSERT INTO projects (id, name, path) VALUES (11, 'crm', 'C:\crm')`,
		`INSERT INTO agent_projects (agent_id, project_id) VALUES (7, 11)`,
	)
	seedAgentReferences(t, repository, "test")
	config.Agents = map[string]settingsdomain.AgentConfig{"測試助手": {ID: int64Pointer(7), ProviderID: 1, Enabled: true}}

	loaded := saveAndLoad(ctx, t, repository, config)

	if rows := readStrings(t, repository, agentIdentities); !slices.Equal(rows, []string{`7|測試助手|C:\work\test|11`}) {
		t.Fatalf("agents %q", rows)
	}
	want := []string{"brain:測試助手", "schedule:測試助手", "followup:測試助手", "advice:測試助手", "session:測試助手"}
	if rows := readStrings(t, repository, agentReferences); !slices.Equal(rows, want) {
		t.Fatalf("references %q", rows)
	}
	agent := loaded.Agents["測試助手"]
	if loaded.Brain.Agent != "測試助手" || agent.ID == nil || *agent.ID != 7 || agent.HomeDir == nil || *agent.HomeDir != `C:\work\test` ||
		agent.Projects == nil || !slices.Equal(*agent.Projects, []int64{11}) {
		t.Fatalf("brain %q, agent %+v", loaded.Brain.Agent, agent)
	}
}

// Feature: 設定儲存
//
//	Scenario: 兩個 agent 互換名稱，引用跟著各自的編號（go-session-storage: Saving settings preserves unchanged agents）
//	  Given claude-code 與 codex，排程等引用指向 claude-code
//	  When 兩個編號互換名稱儲存
//	  Then 編號保留，引用是原 claude-code 的新名稱 codex
func Test_SettingsRepository_Save_SwappedNames_ReferencesFollowTheID(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	loaded := saveAndLoad(ctx, t, repository, config)
	seedAgentReferences(t, repository, "claude-code")
	first, second := loaded.Agents["claude-code"], loaded.Agents["codex"]
	config.Agents = map[string]settingsdomain.AgentConfig{"codex": first, "claude-code": second}
	config.Brain.Agent = "codex"

	swapped := saveAndLoad(ctx, t, repository, config)

	if *swapped.Agents["codex"].ID != *first.ID || *swapped.Agents["claude-code"].ID != *second.ID || swapped.Agents["codex"].ProviderID != first.ProviderID {
		t.Fatalf("agents %+v", swapped.Agents)
	}
	want := []string{"brain:codex", "schedule:codex", "followup:codex", "advice:codex", "session:codex"}
	if rows := readStrings(t, repository, agentReferences); !slices.Equal(rows, want) {
		t.Fatalf("references %q", rows)
	}
}

// Feature: 設定儲存
//
//	Scenario: 刪除後的編號不重用；編號 0 的同名 agent 是新的（agent-home: Agents have a stable id and a home）
//	  Given claude-code 與 codex，codex 有自訂家
//	  When 刪掉 codex 再新增 other；接著在同一次儲存把 other 換成編號 0 的 other
//	  Then 每次新增都得到沒用過的編號，家是空白
//
// spectra-scenario: agent-home / Deleted id is not reused
func Test_SettingsRepository_Save_NewAgents_GetUnusedIDs(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	saveAndLoad(ctx, t, repository, config)
	execStatements(t, repository, `UPDATE agents SET home_dir = 'C:\work\codex' WHERE name = 'codex'`)
	delete(config.Agents, "codex")
	saveAndLoad(ctx, t, repository, config)
	config.Agents["other"] = settingsdomain.AgentConfig{ProviderID: 1, Enabled: true}
	saveAndLoad(ctx, t, repository, config)
	added := readStrings(t, repository, agentIdentities)
	config.Agents["other"] = settingsdomain.AgentConfig{ID: int64Pointer(0), ProviderID: 1, Enabled: true}

	saveAndLoad(ctx, t, repository, config)

	if replaced := readStrings(t, repository, agentIdentities); !slices.Equal(added, []string{"1|claude-code||-", "3|other||-"}) ||
		!slices.Equal(replaced, []string{"1|claude-code||-", "4|other||-"}) {
		t.Fatalf("added %q, replaced %q", added, replaced)
	}
}

// Feature: 設定儲存
//
//	Scenario: 勾選的專案寫進可存取清單，沒帶時保留，刪除 agent 或專案時清掉（agent-home: Agent accessible projects）
//	  Given 專案 crm、telebrain
//	  When codex 勾兩個（含一個不存在的編號）儲存、再以沒帶清單與家儲存、改成清空家、刪除專案、刪除 agent
//	  Then 清單依序是兩個、兩個、兩個、一個、沒有；帶空字串的家才被清空
//
// spectra-scenario: agent-home / Select projects
func Test_SettingsRepository_Save_AgentProjectsAndHome(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	execStatements(t, repository, `INSERT INTO projects (id, name, path) VALUES (11, 'crm', 'C:\crm'), (12, 'telebrain', 'C:\tb')`)
	config.Agents["codex"] = settingsdomain.AgentConfig{ProviderID: 6, HomeDir: textPointer(` C:\work\codex `), Projects: &[]int64{12, 11, 99}}
	chosen := saveAndLoad(ctx, t, repository, config).Agents["codex"]

	config.Agents["codex"] = settingsdomain.AgentConfig{ProviderID: 6}
	kept := saveAndLoad(ctx, t, repository, config).Agents["codex"]
	config.Agents["codex"] = settingsdomain.AgentConfig{ProviderID: 6, HomeDir: textPointer("")}
	cleared := saveAndLoad(ctx, t, repository, config).Agents["codex"]
	execStatements(t, repository, `DELETE FROM projects WHERE id = 12`)
	afterProject := readStrings(t, repository, `SELECT project_id FROM agent_projects`)
	delete(config.Agents, "codex")
	saveAndLoad(ctx, t, repository, config)

	if *chosen.HomeDir != `C:\work\codex` || !slices.Equal(*chosen.Projects, []int64{11, 12}) ||
		*kept.HomeDir != `C:\work\codex` || !slices.Equal(*kept.Projects, []int64{11, 12}) ||
		*cleared.HomeDir != "" || !slices.Equal(*cleared.Projects, []int64{11, 12}) {
		t.Fatalf("chosen %q %v, kept %q %v, cleared %q %v", *chosen.HomeDir, *chosen.Projects, *kept.HomeDir, *kept.Projects, *cleared.HomeDir, *cleared.Projects)
	}
	if left := readStrings(t, repository, `SELECT project_id FROM agent_projects`); !slices.Equal(afterProject, []string{"11"}) || len(left) != 0 {
		t.Fatalf("after project %q, after agent %q", afterProject, left)
	}
}
