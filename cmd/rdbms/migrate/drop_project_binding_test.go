package migrate

import (
	"context"
	"io"
	"reflect"
	"testing"

	"gorm.io/gorm"
)

// dropProjectBindingVersion is the migration that removes the project binding of sessions and the project system prompt.
const dropProjectBindingVersion = 1796312000

const (
	unboundSessions = `SELECT id || '|' || chat_id || '|' || ifnull(thread_id, '-') || '|' || agent_session_id || '|' || ifnull(agent, '-') || '|' ||
		ifnull(system_prompt, '-') || '|' || ifnull(summary, '-') || '|' || updated_at FROM sessions ORDER BY id`
	sessionAndProjectColumns = `SELECT m.name || '.' || c.name FROM sqlite_master m, pragma_table_info(m.name) c
		WHERE m.name IN ('sessions', 'projects') AND c.name IN ('project_id', 'system_prompt') ORDER BY 1`
)

// openBeforeDroppingBinding is a database of the former version with sessions bound to projects.
func openBeforeDroppingBinding(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(dropProjectBindingVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db,
		`INSERT INTO agents (name, provider_id) VALUES ('claude-code', 1)`,
		`INSERT INTO projects (id, name, path, system_prompt) VALUES (11, 'crm', 'C:\crm', '先跑測試')`,
		`INSERT INTO sessions (chat_id, thread_id, agent_session_id, agent, project_id, system_prompt, summary) VALUES
			(1, 5, 'a', 'claude-code', 11, '話題指示', 's1'), (1, NULL, 'b', NULL, NULL, NULL, NULL)`,
	)
	return ctx, db
}

// Feature: 拿掉話題綁專案
//
//	Scenario: 兩個欄位移除，session 逐欄保留，agent 外鍵與索引仍在、改名連動（agent-session-home: Conversation sessions run in the agent home）
//	  Given 有綁專案與沒綁專案的 session、有 system prompt 的專案
//	  When 升級，再把 agent 改名
//	  Then sessions 沒有 project_id、projects 沒有 system_prompt；兩列其他欄位不變；外鍵只剩 agent；索引在；foreign_key_check 空；session 跟著新名字
func Test_Migrate_DropProjectBinding_KeepsSessions(t *testing.T) {
	ctx, db := openBeforeDroppingBinding(t)
	before := readText(ctx, t, db, unboundSessions)

	if err := runVersions(ctx, db, io.Discard, versionsThrough(dropProjectBindingVersion)); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertRows(ctx, t, db, sessionAndProjectColumns, "sessions.system_prompt")
	if after := readText(ctx, t, db, unboundSessions); len(after) != 2 || !reflect.DeepEqual(after, before) {
		t.Fatalf("sessions %q, before %q", after, before)
	}
	assertRows(ctx, t, db, sessionForeignKeys, "agent -> agents(name) CASCADE / SET NULL")
	assertRows(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = 'sessions' AND sql IS NOT NULL`, "idx_sessions_conversation")
	assertRows(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	assertRows(ctx, t, db, `SELECT name || '|' || path FROM projects`, `crm|C:\crm`)
	execAll(ctx, t, db, `UPDATE agents SET name = '助手'`)
	assertRows(ctx, t, db, `SELECT ifnull(agent, '-') FROM sessions ORDER BY id`, "助手", "-")
}

// Feature: 拿掉話題綁專案
//
//	Scenario: 再執行一次沒有變化
//	  Given 升級後的資料庫
//	  When 再呼叫一次這個 migration 的 Up
//	  Then 結構與資料不變
func Test_Migrate_DropProjectBinding_RunsTwice(t *testing.T) {
	ctx, db := openBeforeDroppingBinding(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(dropProjectBindingVersion)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	snapshot := func() []string {
		rows := readText(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name IN ('sessions', 'projects') AND sql IS NOT NULL ORDER BY name`)
		return append(rows, readText(ctx, t, db, unboundSessions)...)
	}
	before := snapshot()

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, version := range versions {
			if version.ID == dropProjectBindingVersion {
				return version.Func.Up(tx)
			}
		}
		t.Fatal("the version is not registered")
		return nil
	})

	if err != nil || !reflect.DeepEqual(snapshot(), before) {
		t.Fatalf("err %v\nafter %q\nbefore %q", err, snapshot(), before)
	}
}
