package migrate

import (
	"io"
	"reflect"
	"testing"
)

const legacyAgentsTable = `CREATE TABLE agents (
	name TEXT PRIMARY KEY, profile TEXT NOT NULL, command TEXT NOT NULL DEFAULT '', args_json TEXT,
	model TEXT, effort TEXT, good_at TEXT NOT NULL DEFAULT '', enabled INTEGER NOT NULL DEFAULT 1)`

// Feature: agents 資料表
//
//	Scenario: Rust 版沒有約束的 agents 表升級後保留每個 agent 的欄位並可重跑
//	  Given 沒有 profile 約束的舊 agents 表與五筆資料
//	  When Migrate 兩次
//	  Then 五個 agent 的模型、effort、說明與啟用狀態都保留，kind 由 provider 提供，第二次不改變資料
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

	got := readText(ctx, t, db, `SELECT a.name || '|' || p.name || '|' || ifnull(a.model, '-') || '|' || ifnull(a.effort, '-') || '|' || a.good_at || '|' || a.enabled
		FROM agents a JOIN providers p ON p.id = a.provider_id ORDER BY a.name`)
	want := []string{
		"claude-code|Claude Code|haiku|-|寫程式|1",
		"cursor|Cursor|-|-||1",
		"kiro|Kiro|claude-haiku-5.5|high||0",
		"other|Claude Code|-|-||1",
		"web-debugger|Cursor|-|-|除錯|1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("agents = %v", got)
	}
}
