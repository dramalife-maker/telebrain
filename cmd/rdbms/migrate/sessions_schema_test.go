package migrate

import (
	"context"
	"io"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

const legacySessionsTable = `CREATE TABLE sessions (
	chat_id TEXT NOT NULL, thread_id TEXT, acp_session_id TEXT NOT NULL, agent TEXT NOT NULL,
	project_id INTEGER, system_prompt TEXT, summary TEXT,
	updated_at TEXT NOT NULL DEFAULT (datetime('now')), PRIMARY KEY (chat_id, thread_id))`

type migrateFixture struct {
	ctx context.Context
	db  *gorm.DB
}

type sessionRow struct {
	ID             int64
	ChatID         int64
	ThreadID       *int64
	AgentSessionID string
	Agent          *string
	Summary        *string
}

func (fixture migrateFixture) listSessions(t *testing.T) []sessionRow {
	t.Helper()
	var rows []sessionRow
	query := `SELECT id, chat_id, thread_id, agent_session_id, agent, summary FROM sessions ORDER BY chat_id, ifnull(thread_id, 0)`
	if err := fixture.db.WithContext(fixture.ctx).Raw(query).Scan(&rows).Error; err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	return rows
}

func (fixture migrateFixture) upSessions() error {
	return (&files.Migrate1795181517{}).Up(fixture.db.WithContext(fixture.ctx))
}

// migratedWithLegacySessions migrates an empty database, then replaces sessions with the legacy shape and the given rows.
func migratedWithLegacySessions(t *testing.T, rows string) migrateFixture {
	t.Helper()
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db,
		`INSERT INTO agents (name, profile) VALUES ('cursor', 'cursor'), ('claude-code', 'claude-code')`,
		`DROP TABLE sessions`,
		legacySessionsTable,
		rows,
	)
	return migrateFixture{ctx: ctx, db: db}
}

// Feature: sessions 資料表
//
//	Scenario: 舊列轉成整數識別、新欄名與 agent 外鍵（go-sessions-schema: Migration preserves existing session data）
//	  Given 舊 sessions 有話題列、主聊天列、agent 不在 agents 的列
//	  When 執行 sessions 遷移
//	  Then 識別欄位成為整數，摘要與 session id 保留，不存在的 agent 變 NULL
func Test_Migrate_RebuildsSessions_ConvertsLegacyRows(t *testing.T) {
	fixture := migratedWithLegacySessions(t, `INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent, summary, updated_at) VALUES
		('-1002346896729', '1348', 'abc', 'cursor', 'S1', '2026-11-05 10:00:00+08:00'),
		('975702961', NULL, 'def', 'claude-code', NULL, '2026-11-05 11:00:00+08:00'),
		('975702961', '1245330', 'ghi', 'retired', 'S3', '2026-11-05 12:00:00+08:00')`)

	if err := fixture.upSessions(); err != nil {
		t.Fatal(err)
	}

	rows := fixture.listSessions(t)
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	group, main, retired := rows[0], rows[1], rows[2]
	if group.ChatID != -1002346896729 || group.ThreadID == nil || *group.ThreadID != 1348 || group.AgentSessionID != "abc" ||
		group.Agent == nil || *group.Agent != "cursor" || group.Summary == nil || *group.Summary != "S1" {
		t.Fatalf("group row = %+v", group)
	}
	if main.ChatID != 975702961 || main.ThreadID != nil || main.AgentSessionID != "def" || main.Agent == nil || *main.Agent != "claude-code" {
		t.Fatalf("main row = %+v", main)
	}
	if retired.ThreadID == nil || *retired.ThreadID != 1245330 || retired.Agent != nil || retired.Summary == nil || *retired.Summary != "S3" {
		t.Fatalf("retired row = %+v", retired)
	}
}

// Feature: sessions 資料表
//
//	Scenario: 重複的主聊天列只保留最新的一列（go-sessions-schema: Migration preserves existing session data）
//	  Given 舊 sessions 有兩列 chat 1001 的主聊天，更新時間不同
//	  When 執行 sessions 遷移
//	  Then 只剩更新時間較晚的一列
func Test_Migrate_RebuildsSessions_CollapsesDuplicateMainChats(t *testing.T) {
	fixture := migratedWithLegacySessions(t, `INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent, updated_at) VALUES
		('1001', NULL, 'old', 'cursor', '2026-11-01 10:00:00+08:00'),
		('1001', NULL, 'new', 'cursor', '2026-11-05 10:00:00+08:00')`)

	if err := fixture.upSessions(); err != nil {
		t.Fatal(err)
	}

	rows := fixture.listSessions(t)
	if len(rows) != 1 || rows[0].AgentSessionID != "new" {
		t.Fatalf("rows = %+v", rows)
	}
}

// Feature: sessions 資料表
//
//	Scenario: 識別欄位不是整數時中止且舊表不變（go-sessions-schema: Migration preserves existing session data）
//	  Given 舊 sessions 有一列 chat_id 為 abc
//	  When 執行 sessions 遷移
//	  Then 回傳指出該列的錯誤，舊表仍是文字識別欄位且資料不變
func Test_Migrate_RebuildsSessions_AbortsOnNonNumericIdentifier(t *testing.T) {
	fixture := migratedWithLegacySessions(t, `INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent) VALUES
		('1001', NULL, 'ok', 'cursor'), ('abc', NULL, 'bad', 'cursor')`)

	err := fixture.upSessions()

	if err == nil || !strings.Contains(err.Error(), "abc") {
		t.Fatalf("err = %v", err)
	}
	var kind string
	var count int64
	fixture.db.WithContext(fixture.ctx).Raw(`SELECT type FROM pragma_table_info('sessions') WHERE name = 'chat_id'`).Scan(&kind)
	fixture.db.WithContext(fixture.ctx).Raw(`SELECT COUNT(*) FROM sessions`).Scan(&count)
	if !strings.EqualFold(kind, "TEXT") || count != 2 {
		t.Fatalf("chat_id type %q, rows %d", kind, count)
	}
}

// Feature: sessions 資料表
//
//	Scenario: 已是新形狀時再執行不改變任何東西（go-sessions-schema: Migration preserves existing session data）
//	  Given 已遷移的 sessions 與一列資料
//	  When 再執行 sessions 遷移
//	  Then 不報錯且同一列的 id 與內容不變
func Test_Migrate_RebuildsSessions_SecondRunChangesNothing(t *testing.T) {
	fixture := migratedWithLegacySessions(t, `INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent) VALUES ('1001', '5', 'x', 'cursor')`)
	if err := fixture.upSessions(); err != nil {
		t.Fatal(err)
	}
	before := fixture.listSessions(t)

	if err := fixture.upSessions(); err != nil {
		t.Fatal(err)
	}

	after := fixture.listSessions(t)
	if len(before) != 1 || len(after) != 1 || after[0].ID != before[0].ID || after[0].AgentSessionID != "x" {
		t.Fatalf("before %+v after %+v", before, after)
	}
}

// Feature: sessions 資料表
//
//	Scenario: agents 與 sessions 一起遷移時 session 的 agent 保留（go-sessions-schema: Migration preserves existing session data）
//	  Given 沒有 profile 約束的舊 agents 表與參照它的舊 sessions 列
//	  When 完整 Migrate
//	  Then agents 先重建、sessions 後重建，session 的 agent 與摘要保留
func Test_Migrate_KeepsSessionAgent_WhenAgentsAreRebuilt(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	execAll(ctx, t, db,
		legacyAgentsTable,
		legacySessionsTable,
		`INSERT INTO agents (name, profile) VALUES ('cursor', 'cursor')`,
		`INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent, summary) VALUES ('1001', NULL, 'a', 'cursor', 'keep me')`,
	)

	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}

	rows := migrateFixture{ctx: ctx, db: db}.listSessions(t)
	if len(rows) != 1 || rows[0].Agent == nil || *rows[0].Agent != "cursor" || rows[0].Summary == nil || *rows[0].Summary != "keep me" {
		t.Fatalf("rows = %+v", rows)
	}
}

// Feature: sessions 資料表
//
//	Scenario: 新形狀由資料庫保證唯一與外鍵（go-sessions-schema: One main-chat session per chat、Session agent is a nullable reference to a configured agent）
//	  Given 新形狀的 sessions、agents 有 cursor 與一列主聊天
//	  When 重複寫入同一個主聊天、寫入不存在的 agent、刪除 cursor
//	  Then 重複與不存在的 agent 被拒絕；刪除 cursor 後 session 與摘要仍在且 agent 為 NULL
func Test_Migrate_Sessions_EnforcesUniquenessAndAgentReference(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db,
		`INSERT INTO agents (name, profile) VALUES ('cursor', 'cursor')`,
		`INSERT INTO sessions (chat_id, thread_id, agent_session_id, agent, summary) VALUES (1001, NULL, 'a', 'cursor', 'S')`,
	)

	duplicate := db.WithContext(ctx).Exec(`INSERT INTO sessions (chat_id, thread_id, agent_session_id, agent) VALUES (1001, NULL, 'b', 'cursor')`).Error
	unknown := db.WithContext(ctx).Exec(`INSERT INTO sessions (chat_id, thread_id, agent_session_id, agent) VALUES (1002, NULL, 'c', 'ghost')`).Error
	execAll(ctx, t, db, `DELETE FROM agents WHERE name = 'cursor'`)

	if duplicate == nil || unknown == nil {
		t.Fatalf("duplicate err = %v, unknown agent err = %v", duplicate, unknown)
	}
	rows := migrateFixture{ctx: ctx, db: db}.listSessions(t)
	if len(rows) != 1 || rows[0].Agent != nil || rows[0].Summary == nil || *rows[0].Summary != "S" || rows[0].AgentSessionID != "a" {
		t.Fatalf("rows = %+v", rows)
	}
}

// Feature: sessions 資料表
//
//	Scenario: 指向已刪除專案的 project_id 改為 NULL，其他欄位與有效的專案綁定保留（go-db-hardening: Session rebuild tolerates orphan projects）
//	  Given 專案 1 存在；舊 sessions 有綁專案 1、綁已刪除專案 99、沒有專案的三列
//	  When 執行 sessions 遷移
//	  Then 遷移成功；綁專案 1 的列保留專案，孤兒列的 project_id 為 NULL 且其他欄位不變，沒有專案的列仍是 NULL；foreign_key_check 無輸出
func Test_Migrate_RebuildsSessions_OrphanProjectBecomesNull(t *testing.T) {
	fixture := migratedWithLegacySessions(t, `INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent, project_id, summary) VALUES
		('1', NULL, 'a', 'cursor', 1, 'S1'),
		('2', NULL, 'b', 'cursor', 99, 'S2'),
		('3', NULL, 'c', 'cursor', NULL, 'S3')`)
	execAll(fixture.ctx, t, fixture.db, `INSERT INTO projects (id, name, path) VALUES (1, 'alpha', '/a')`)

	err := fixture.upSessions()

	var rows []struct {
		ChatID         int64
		AgentSessionID string
		ProjectID      *int64
		Summary        *string
	}
	if listErr := fixture.db.WithContext(fixture.ctx).Raw("SELECT chat_id, agent_session_id, project_id, summary FROM sessions ORDER BY chat_id").Scan(&rows).Error; listErr != nil {
		t.Fatal(listErr)
	}
	var violations []map[string]any
	if checkErr := fixture.db.WithContext(fixture.ctx).Raw("PRAGMA foreign_key_check").Scan(&violations).Error; checkErr != nil {
		t.Fatal(checkErr)
	}
	if err != nil || len(rows) != 3 || len(violations) != 0 {
		t.Fatalf("err %v, rows %+v, violations %v", err, rows, violations)
	}
	if rows[0].ProjectID == nil || *rows[0].ProjectID != 1 || rows[1].ProjectID != nil || rows[2].ProjectID != nil {
		t.Fatalf("project ids = %v %v %v", rows[0].ProjectID, rows[1].ProjectID, rows[2].ProjectID)
	}
	if rows[1].AgentSessionID != "b" || rows[1].Summary == nil || *rows[1].Summary != "S2" {
		t.Fatalf("orphan row = %+v", rows[1])
	}
}
