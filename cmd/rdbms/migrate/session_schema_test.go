package migrate

import (
	"io"
	"testing"
)

const legacyAgentsTable = `CREATE TABLE agents (
	name TEXT PRIMARY KEY, profile TEXT NOT NULL, command TEXT NOT NULL DEFAULT '', args_json TEXT,
	model TEXT, effort TEXT, good_at TEXT NOT NULL DEFAULT '', enabled INTEGER NOT NULL DEFAULT 1)`

// Feature: agents 資料表
//
//	Scenario: profile 只接受五個已知值（go-sessions-schema: Agent profile is constrained in the database）
//	  Given 空資料庫 Migrate 完成
//	  When 以五個已知 profile 與 unknown 各寫入一筆 agent
//	  Then 五個已知的成功，unknown 被約束拒絕
func Test_Migrate_ConstrainsAgentProfile_AcceptsFiveRejectsUnknown(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}

	for _, profile := range []string{"claude-code", "cursor", "codex", "agy", "kiro"} {
		if err := db.WithContext(ctx).Exec(`INSERT INTO agents (name, profile) VALUES (?, ?)`, "agent-"+profile, profile).Error; err != nil {
			t.Fatalf("profile %s was refused: %v", profile, err)
		}
	}
	if err := db.WithContext(ctx).Exec(`INSERT INTO agents (name, profile) VALUES ('bad', 'unknown')`).Error; err == nil {
		t.Fatal("profile unknown was accepted")
	}
}

// Feature: agents 資料表
//
//	Scenario: 舊的 agents 表重建後保留資料並可重跑（go-sessions-schema: Agent profile is constrained in the database）
//	  Given 沒有 profile 約束的舊 agents 表與五筆資料
//	  When Migrate 兩次
//	  Then 五筆資料的欄位都保留，約束生效，第二次不改變資料
func Test_Migrate_RebuildsLegacyAgents_PreservesRows(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	execAll(ctx, t, db,
		legacyAgentsTable,
		`INSERT INTO agents (name, profile, command, args_json, model, effort, good_at, enabled) VALUES
			('claude-code', 'claude-code', 'claude-agent-acp', '["--allowedTools","mcp__*"]', 'haiku', NULL, '寫程式', 1),
			('cursor', 'cursor', 'agent', '["acp"]', NULL, NULL, '', 1),
			('kiro', 'kiro', 'kiro-cli', '["acp"]', 'claude-haiku-5.5', 'high', '', 0),
			('web-debugger', 'cursor', 'agent', NULL, NULL, NULL, '除錯', 1),
			('other', 'claude-code', '', NULL, NULL, NULL, '', 1)`,
	)

	for run := 0; run < 2; run++ {
		if err := Run(ctx, db, io.Discard); err != nil {
			t.Fatalf("Migrate run %d: %v", run, err)
		}
	}

	var rows []struct {
		Name, Profile, Command, GoodAt string
		ArgsJSON, Model, Effort        *string
		Enabled                        int64
	}
	if err := db.WithContext(ctx).Raw(`SELECT name, profile, command, args_json, model, effort, good_at, enabled FROM agents ORDER BY name`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("agents = %+v", rows)
	}
	kiro := rows[2]
	if kiro.Name != "kiro" || kiro.Command != "kiro-cli" || kiro.ArgsJSON == nil || *kiro.ArgsJSON != `["acp"]` ||
		kiro.Model == nil || *kiro.Model != "claude-haiku-5.5" || kiro.Effort == nil || *kiro.Effort != "high" || kiro.Enabled != 0 {
		t.Fatalf("kiro row = %+v", kiro)
	}
	if web := rows[4]; web.Name != "web-debugger" || web.ArgsJSON != nil || web.GoodAt != "除錯" {
		t.Fatalf("web-debugger row = %+v", web)
	}
	if err := db.WithContext(ctx).Exec(`INSERT INTO agents (name, profile) VALUES ('bad', 'unknown')`).Error; err == nil {
		t.Fatal("profile unknown was accepted after the rebuild")
	}
}
