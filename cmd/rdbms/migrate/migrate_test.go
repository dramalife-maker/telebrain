package migrate

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"pkg/rdbms"

	"gorm.io/gorm"
)

func openTemporaryDatabase(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	return ctx, db
}

func listColumns(ctx context.Context, t *testing.T, db *gorm.DB, table string) map[string]bool {
	t.Helper()
	var rows []struct{ Name string }
	if err := db.WithContext(ctx).Raw("SELECT name FROM pragma_table_info(?)", table).Scan(&rows).Error; err != nil {
		t.Fatalf("table_info(%s): %v", table, err)
	}
	columns := map[string]bool{}
	for _, row := range rows {
		columns[row.Name] = true
	}
	return columns
}

// Feature: SQLite schema
//
//	Scenario: 空檔建立與 Rust 版相同的資料表（go-runtime-skeleton: Command line and database compatibility）
//	  Given 空的資料庫檔
//	  When 呼叫 Migrate
//	  Then 每個 Rust schema 的資料表都存在，且 app_settings 含所有設定欄位
func Test_Migrate_CreatesRustTables_EmptyDatabase(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)

	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	wantTables := []string{
		"todos", "todo_types", "todo_connectors", "todo_sync_settings", "todo_sync_links", "todo_sync_runs",
		"memories", "projects", "project_proposals", "schedules", "doc_downloads", "followups", "sessions",
		"agent_models", "audit_log", "app_settings", "inbox_whitelist", "chat_allowed", "agents",
		"inbox_advice_batches", "inbox_advice_inputs", "inbox_advice_messages", "inbox_candidates",
	}
	for _, table := range wantTables {
		if len(listColumns(ctx, t, db, table)) == 0 {
			t.Errorf("table %s was not created", table)
		}
	}
	for _, column := range []string{"chat_token", "mcp_port", "brain_briefing", "heartbeat_active_hours", "inbox_advice_enabled"} {
		if !listColumns(ctx, t, db, "app_settings")[column] {
			t.Errorf("app_settings lacks column %s", column)
		}
	}
}

// Feature: SQLite schema
//
//	Scenario: 重複執行冪等
//	  Given 已 Migrate 的資料庫與一筆 app_settings
//	  When 再次 Migrate
//	  Then 不報錯且資料保留
func Test_Migrate_IsIdempotent_KeepsData(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := db.WithContext(ctx).Exec("INSERT INTO app_settings (id, chat_token) VALUES (1, 'kept')").Error; err != nil {
		t.Fatal(err)
	}

	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}

	var token string
	if err := db.WithContext(ctx).Raw("SELECT chat_token FROM app_settings WHERE id = 1").Scan(&token).Error; err != nil {
		t.Fatal(err)
	}
	if token != "kept" {
		t.Fatalf("chat_token = %q, want kept", token)
	}
}

// Feature: SQLite schema
//
//	Scenario: 舊資料庫補上欄位並移除過時欄位
//	  Given 缺少 brain_briefing、含 permissions_bypass_default 的 app_settings 與缺少 title 的 todos
//	  When 呼叫 Migrate
//	  Then 缺的欄位被補上，過時欄位被移除，既有資料保留
func Test_Migrate_UpgradesLegacyTables_AddsAndDropsColumns(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	legacy := []string{
		`CREATE TABLE app_settings (id INTEGER PRIMARY KEY CHECK (id = 1), chat_token TEXT NOT NULL DEFAULT '', permissions_bypass_default INTEGER NOT NULL DEFAULT 0)`,
		`INSERT INTO app_settings (id, chat_token) VALUES (1, 'old-token')`,
		`CREATE TABLE todos (id INTEGER PRIMARY KEY, content TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','doing','done','cancelled')), due_at TEXT, created_at TEXT NOT NULL DEFAULT (datetime('now')), updated_at TEXT NOT NULL DEFAULT (datetime('now')))`,
		`INSERT INTO todos (id, content, status) VALUES (7, 'milk', 'done')`,
	}
	for _, statement := range legacy {
		if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
			t.Fatalf("seed legacy schema: %v", err)
		}
	}

	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	settingsColumns := listColumns(ctx, t, db, "app_settings")
	if !settingsColumns["brain_briefing"] || !settingsColumns["inbox_todo_instruction"] {
		t.Errorf("app_settings was not upgraded: %v", settingsColumns)
	}
	if settingsColumns["permissions_bypass_default"] {
		t.Error("obsolete column permissions_bypass_default was kept")
	}
	if !listColumns(ctx, t, db, "todos")["title"] {
		t.Error("todos.title was not added")
	}
	var row struct {
		ChatToken   string
		CompletedAt *string
	}
	if err := db.WithContext(ctx).Raw("SELECT (SELECT chat_token FROM app_settings WHERE id = 1) AS chat_token, (SELECT completed_at FROM todos WHERE id = 7) AS completed_at").Scan(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.ChatToken != "old-token" || row.CompletedAt == nil {
		t.Fatalf("legacy data not preserved or backfilled: %+v", row)
	}
}
