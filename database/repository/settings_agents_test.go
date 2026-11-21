package repository

import (
	"testing"

	settingsdomain "telebrain/domain/settings"
)

type storedSession struct {
	Agent   *string
	Summary *string
}

func readSessions(t *testing.T, repository *SettingsRepository) []storedSession {
	t.Helper()
	var rows []storedSession
	if err := repository.db.Raw("SELECT agent, summary FROM sessions ORDER BY chat_id").Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func seedSessions(t *testing.T, repository *SettingsRepository) {
	t.Helper()
	err := repository.db.Exec(`INSERT INTO sessions (chat_id, thread_id, agent_session_id, agent, summary) VALUES
		(1001, NULL, 'a', 'claude-code', '摘要一'), (1002, NULL, 'b', 'codex', '摘要二')`).Error
	if err != nil {
		t.Fatal(err)
	}
}

// Feature: 設定儲存
//
//	Scenario: 儲存相同的 agents 不改變任何 session（go-sessions-schema: Saving settings preserves unchanged agents）
//	  Given 已儲存 claude-code 與 codex，兩個 session 各參照一個並有摘要
//	  When 以同樣的 agents 再儲存一次
//	  Then 每個 session 仍參照原 agent，摘要都在
func Test_SettingsRepository_Save_SameAgents_KeepsSessionAgents(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	seedSessions(t, repository)

	if err := repository.Save(ctx, config); err != nil {
		t.Fatalf("second Save: %v", err)
	}

	rows := readSessions(t, repository)
	if len(rows) != 2 || rows[0].Agent == nil || *rows[0].Agent != "claude-code" || rows[1].Agent == nil || *rows[1].Agent != "codex" ||
		rows[0].Summary == nil || *rows[0].Summary != "摘要一" || rows[1].Summary == nil || *rows[1].Summary != "摘要二" {
		t.Fatalf("sessions = %+v", rows)
	}
}

// Feature: 設定儲存
//
//	Scenario: 從設定移除 agent 後它的 session 變成沒有 agent（go-sessions-schema: Saving settings preserves unchanged agents）
//	  Given 已儲存 claude-code 與 codex，兩個 session 各參照一個並有摘要
//	  When 儲存不含 codex 的設定
//	  Then codex 的資料列消失，參照它的 session 仍在、摘要仍在、agent 為 NULL，另一個 session 不變
func Test_SettingsRepository_Save_RemovedAgent_ClearsSessionAgent(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	seedSessions(t, repository)
	delete(config.Agents, "codex")

	if err := repository.Save(ctx, config); err != nil {
		t.Fatalf("Save: %v", err)
	}

	rows := readSessions(t, repository)
	result, err := repository.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, isStored := result.Config.Agents["codex"]; isStored || len(result.Config.Agents) != 1 {
		t.Fatalf("agents = %+v", result.Config.Agents)
	}
	if len(rows) != 2 || rows[0].Agent == nil || *rows[0].Agent != "claude-code" ||
		rows[1].Agent != nil || rows[1].Summary == nil || *rows[1].Summary != "摘要二" {
		t.Fatalf("sessions = %+v", rows)
	}
}

// Feature: 設定儲存
//
//	Scenario: 修改 agent 欄位後它的 session 仍參照它（go-sessions-schema: Saving settings preserves unchanged agents）
//	  Given 已儲存 claude-code（沒有 model）且有一個 session 參照它
//	  When 儲存把 claude-code 的 model 改成 sonnet
//	  Then agent 的 model 是 sonnet，session 仍參照 claude-code
func Test_SettingsRepository_Save_EditedAgent_KeepsSessionAgent(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	seedSessions(t, repository)
	model := "sonnet"
	edited := config.Agents["claude-code"]
	edited.Model = &model
	config.Agents["claude-code"] = edited

	if err := repository.Save(ctx, config); err != nil {
		t.Fatalf("Save: %v", err)
	}

	rows := readSessions(t, repository)
	result, err := repository.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	agent := result.Config.Agents["claude-code"]
	if agent.Model == nil || *agent.Model != "sonnet" || agent.Profile != settingsdomain.ProfileClaudeCode {
		t.Fatalf("agent = %+v", agent)
	}
	if len(rows) != 2 || rows[0].Agent == nil || *rows[0].Agent != "claude-code" {
		t.Fatalf("sessions = %+v", rows)
	}
}

// Feature: 設定儲存
//
//	Scenario: agy 省略指令與參數時存成 agy 與 ["acp"]（go-agent-registry: Profile defaults have a single source）
//	  Given 沒有指令與參數的 agy agent
//	  When 儲存再載入
//	  Then 指令是 agy、參數是 ["acp"]
func Test_SettingsRepository_Save_AgyDefaults(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	config.Agents = map[string]settingsdomain.AgentConfig{
		"claude-code": {Enabled: true, Profile: settingsdomain.ProfileClaudeCode},
		"agy":         {Enabled: true, Profile: settingsdomain.ProfileAgy},
	}

	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	result, err := repository.Load(ctx)

	agent := result.Config.Agents["agy"]
	if err != nil || agent.Command != "agy" || len(agent.Args) != 1 || agent.Args[0] != "acp" {
		t.Fatalf("agent = %+v err = %v", agent, err)
	}
}
