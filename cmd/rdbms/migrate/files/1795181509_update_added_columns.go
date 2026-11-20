package files

import (
	"gorm.io/gorm"
)

// Migrate1795181509 of the columns added after the first schema version
type Migrate1795181509 struct {
}

// addedColumns lists the columns, in the order the Rust implementation applies them, that older databases may lack.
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
}

// GetDescription of Migrate
func (*Migrate1795181509) GetDescription() string {
	return "補上後來新增的欄位並移除過時欄位"
}

// Up of Migration
func (*Migrate1795181509) Up(db *gorm.DB) error {
	if err := ensureColumns(db, addedColumns); err != nil {
		return err
	}
	return dropColumnIfExists(db, "app_settings", "permissions_bypass_default")
}
