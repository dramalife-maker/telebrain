// Package rdbmscmd creates and upgrades the SQLite schema shared with the Rust implementation.
package rdbmscmd

import (
	"context"
	_ "embed"
	"fmt"

	"gorm.io/gorm"
)

//go:embed schema.sql
var schemaSQL string

type columnDefinition struct {
	table      string
	column     string
	definition string
}

// addedColumns lists columns added after the first schema version, in the order the Rust implementation applies them.
var addedColumns = []columnDefinition{
	{"projects", "system_prompt", "TEXT"},
	{"sessions", "system_prompt", "TEXT"},
	{"sessions", "summary", "TEXT"},
	{"memories", "chat_id", "TEXT"},
	{"memories", "message_thread_id", "TEXT"},
	{"agent_models", "enabled", "INTEGER NOT NULL DEFAULT 1"},
	{"chat_allowed", "label", "TEXT"},
	{"app_settings", "brain_briefing", "TEXT"},
	{"app_settings", "operator_salutation", "TEXT"},
	{"app_settings", "inbox_digest_times_json", `TEXT NOT NULL DEFAULT '["12:30","20:00"]'`},
	{"app_settings", "inbox_raw_retention_days", "INTEGER NOT NULL DEFAULT 30"},
	{"app_settings", "inbox_summary_retention_days", "INTEGER NOT NULL DEFAULT 60"},
	{"app_settings", "inbox_processed_retention_days", "INTEGER NOT NULL DEFAULT 7"},
	{"app_settings", "inbox_user_client_configured", "INTEGER NOT NULL DEFAULT 0"},
	{"app_settings", "inbox_user_client_api_id", "INTEGER"},
	{"app_settings", "inbox_user_client_api_hash", "TEXT NOT NULL DEFAULT ''"},
	{"app_settings", "inbox_todo_destination", "TEXT NOT NULL DEFAULT 'mytodo'"},
	{"app_settings", "inbox_todo_mcp_name", "TEXT NOT NULL DEFAULT ''"},
	{"app_settings", "inbox_todo_mcp_url", "TEXT NOT NULL DEFAULT ''"},
	{"app_settings", "inbox_todo_mcp_token", "TEXT NOT NULL DEFAULT ''"},
	{"app_settings", "inbox_todo_instruction", "TEXT NOT NULL DEFAULT ''"},
	{"inbox_advice_batches", "source_chat_title", "TEXT"},
	{"inbox_advice_batches", "source_thread_title", "TEXT"},
	{"app_settings", "inbox_advice_enabled", "INTEGER NOT NULL DEFAULT 0"},
	{"app_settings", "brain_doc_download_retention_hours", "INTEGER NOT NULL DEFAULT 168"},
	{"app_settings", "heartbeat_enabled", "INTEGER NOT NULL DEFAULT 0"},
	{"app_settings", "heartbeat_interval_minutes", "INTEGER NOT NULL DEFAULT 30"},
	{"app_settings", "heartbeat_active_hours", "TEXT"},
	{"inbox_whitelist", "label", "TEXT"},
	{"schedules", "template_id", "INTEGER"},
	{"schedules", "paused_at", "TEXT"},
	{"schedules", "last_run_at", "TEXT"},
	{"schedules", "last_result", "TEXT"},
	{"schedules", "last_error", "TEXT"},
	{"inbox_advice_batches", "sent_at", "TEXT"},
	{"inbox_advice_batches", "dismissed_at", "TEXT"},
	{"inbox_advice_batches", "resolved_at", "TEXT"},
	{"inbox_advice_batches", "reeval_watermark", "INTEGER"},
	{"inbox_advice_batches", "reeval_attempts", "INTEGER NOT NULL DEFAULT 0"},
	{"inbox_advice_batches", "reeval_next_attempt_at", "TEXT"},
	{"inbox_advice_batches", "proposal_json", "TEXT"},
	{"inbox_advice_batches", "answers_json", "TEXT"},
	{"inbox_advice_batches", "todo_ref", "TEXT"},
	{"todos", "title", "TEXT NOT NULL DEFAULT ''"},
	{"todos", "type_id", "INTEGER"},
	{"todos", "start_at", "TEXT"},
	{"todos", "completed_at", "TEXT"},
	{"todos", "source_type", "TEXT"},
	{"todos", "source", "TEXT"},
	{"todos", "params", "TEXT"},
	{"todo_types", "connector_id", "INTEGER"},
	{"todo_types", "ai_instruction", "TEXT NOT NULL DEFAULT ''"},
	{"todo_connectors", "params", "TEXT NOT NULL DEFAULT '[]'"},
}

// backfills fill columns added by ensure steps; each statement is safe to run repeatedly.
var backfills = []string{
	`UPDATE todos SET completed_at = updated_at WHERE status = 'done' AND completed_at IS NULL`,
	`UPDATE inbox_advice_batches SET sent_at = updated_at WHERE status = 'sent' AND sent_at IS NULL`,
	`UPDATE inbox_advice_batches
	 SET reeval_watermark = COALESCE((SELECT MAX(source_message_id) FROM inbox_advice_inputs WHERE batch_id = inbox_advice_batches.id), 0),
	     reeval_attempts = 0
	 WHERE status = 'sent' AND reeval_watermark IS NULL`,
}

// Migrate creates missing tables, adds missing columns, drops obsolete columns and backfills derived values.
func Migrate(ctx context.Context, db *gorm.DB) error {
	session := db.WithContext(ctx)

	// 1. 套用 schema.sql（全部 IF NOT EXISTS）
	if err := session.Exec(schemaSQL).Error; err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}

	// 2. 補上後來新增的欄位
	for _, definition := range addedColumns {
		if err := ensureColumn(ctx, db, definition); err != nil {
			return err
		}
	}

	// 3. 移除過時欄位
	if err := dropColumnIfExists(ctx, db, "app_settings", "permissions_bypass_default"); err != nil {
		return err
	}

	// 4. 回填新欄位
	for _, statement := range backfills {
		if err := session.Exec(statement).Error; err != nil {
			return fmt.Errorf("backfill: %w", err)
		}
	}
	return nil
}

func hasColumn(ctx context.Context, db *gorm.DB, table, column string) (bool, error) {
	var count int64
	err := db.WithContext(ctx).Raw("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", table, column).Scan(&count).Error
	if err != nil {
		return false, fmt.Errorf("inspect %s.%s: %w", table, column, err)
	}
	return count > 0, nil
}

func ensureColumn(ctx context.Context, db *gorm.DB, definition columnDefinition) error {
	exists, err := hasColumn(ctx, db, definition.table, definition.column)
	if err != nil || exists {
		return err
	}
	statement := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", definition.table, definition.column, definition.definition)
	if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
		return fmt.Errorf("add column %s.%s: %w", definition.table, definition.column, err)
	}
	return nil
}

func dropColumnIfExists(ctx context.Context, db *gorm.DB, table, column string) error {
	exists, err := hasColumn(ctx, db, table, column)
	if err != nil || !exists {
		return err
	}
	if err := db.WithContext(ctx).Exec(fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", table, column)).Error; err != nil {
		return fmt.Errorf("drop column %s.%s: %w", table, column, err)
	}
	return nil
}
