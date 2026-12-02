package files

import (
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"
)

// Migrate1796173624 of the key-value app_settings table
type Migrate1796173624 struct {
}

// GetDescription of Migrate
func (*Migrate1796173624) GetDescription() string {
	return "app_settings 由一列的寬表改成 key-value（key、value、updated_at）"
}

const createKeyValueSettingsTable = `CREATE TABLE app_settings (
	key        TEXT PRIMARY KEY CHECK (key = lower(key) AND length(key) > 0),
	value      TEXT NOT NULL CHECK (json_valid(value)),
	updated_at TEXT NOT NULL
)`

// legacySetting is how one column of the wide table becomes the row of a key: the JSON text value expression and the
// condition a row must meet to be copied. Keys and columns are constants of this file.
type legacySetting struct {
	key       string
	column    string
	value     string
	condition string
}

// textSetting copies a text unless it is NULL or blank; isTrimmed stores it without surrounding spaces.
func textSetting(key, column string, isTrimmed bool) legacySetting {
	value := "json_quote(CAST(" + column + " AS TEXT))"
	if isTrimmed {
		value = "json_quote(trim(CAST(" + column + " AS TEXT)))"
	}
	return legacySetting{key: key, column: column, value: value, condition: column + " IS NOT NULL AND trim(CAST(" + column + " AS TEXT)) != ''"}
}

// numberSetting copies a whole number unless it is NULL or outside [minimum, maximum].
func numberSetting(key, column string, minimum, maximum int64) legacySetting {
	return legacySetting{
		key: key, column: column, value: "CAST(" + column + " AS TEXT)",
		condition: fmt.Sprintf("%s IS NOT NULL AND typeof(%s) = 'integer' AND %s BETWEEN %d AND %d", column, column, column, minimum, maximum),
	}
}

// flagSetting copies a flag as true or false; a state flag only as true.
func flagSetting(key, column string, isState bool) legacySetting {
	if isState {
		return legacySetting{key: key, column: column, value: "'true'", condition: column + " IS NOT NULL AND " + column + " != 0"}
	}
	return legacySetting{key: key, column: column, value: "CASE WHEN " + column + " != 0 THEN 'true' ELSE 'false' END", condition: column + " IS NOT NULL"}
}

// digestTimesSetting copies the digest times when they are a JSON array of texts.
func digestTimesSetting() legacySetting {
	const column = "inbox_digest_times_json"
	return legacySetting{
		key: "inbox.digest_times", column: column, value: "json(" + column + ")",
		condition: "CASE WHEN " + column + " IS NULL OR NOT json_valid(" + column + ") THEN 0 WHEN json_type(" + column + ") != 'array' THEN 0 " +
			"ELSE NOT EXISTS (SELECT 1 FROM json_each(" + column + ") WHERE type != 'text') END",
	}
}

const (
	maxInt64  = 9223372036854775807
	minInt64  = -9223372036854775808
	maxInt32  = 2147483647
	maxUint32 = 4294967295
	maxPort   = 65535
)

// legacySettings are the columns of the wide table and the keys they become (the table of keys is the design of change
// app-settings-kv).
var legacySettings = []legacySetting{
	textSetting("chat.token", "chat_token", false),
	numberSetting("chat.group_id", "chat_group_id", minInt64, maxInt64),
	numberSetting("chat.admin_id", "chat_admin_id", minInt64, maxInt64),
	numberSetting("chat.home_thread_id", "chat_home_thread_id", minInt64, maxInt64),
	textSetting("mcp.host", "mcp_host", false),
	numberSetting("mcp.port", "mcp_port", 1, maxPort),
	textSetting("mcp.token", "mcp_token", false),
	textSetting("brain.agent", "brain_agent", false),
	textSetting("brain.model", "brain_model", false),
	textSetting("brain.effort", "brain_effort", false),
	textSetting("brain.briefing", "brain_briefing", true),
	textSetting("brain.operator_salutation", "operator_salutation", true),
	numberSetting("brain.session_reset_after_hours", "brain_session_reset_after_hours", 1, maxInt64),
	numberSetting("brain.doc_download_retention_hours", "brain_doc_download_retention_hours", 0, maxInt64),
	numberSetting("scheduler.poll_interval_seconds", "scheduler_poll_interval_seconds", 1, maxInt64),
	numberSetting("scheduler.max_lateness_minutes", "scheduler_max_lateness_minutes", 1, maxInt64),
	digestTimesSetting(),
	numberSetting("inbox.raw_retention_days", "inbox_raw_retention_days", 0, maxUint32),
	numberSetting("inbox.summary_retention_days", "inbox_summary_retention_days", 0, maxUint32),
	numberSetting("inbox.processed_retention_days", "inbox_processed_retention_days", 0, maxUint32),
	flagSetting("heartbeat.enabled", "heartbeat_enabled", false),
	numberSetting("heartbeat.interval_minutes", "heartbeat_interval_minutes", 1, maxInt64),
	textSetting("heartbeat.active_hours", "heartbeat_active_hours", true),
	numberSetting("inbox.user_client_api_id", "inbox_user_client_api_id", 1, maxInt32),
	textSetting("inbox.user_client_api_hash", "inbox_user_client_api_hash", false),
	flagSetting("inbox.advice_enabled", "inbox_advice_enabled", false),
	flagSetting("state.inbox_user_client_configured", "inbox_user_client_configured", true),
	flagSetting("state.onboarding_checklist_dismissed", "onboarding_checklist_dismissed", true),
}

// Up replaces the wide app_settings table with the key-value table: rename the old one, create the new one, copy every
// column to its key, check the number of rows copied and drop the old table. A NULL, blank or empty secret has no row, a
// value that cannot be read is not copied (its key reads as the default), any other value is copied even when it equals
// the default. It does nothing when app_settings is key-value already.
func (*Migrate1796173624) Up(db *gorm.DB) error {
	isWide, err := hasColumn(db, "app_settings", "id")
	if err != nil {
		return err
	}
	if !isWide {
		return nil
	}
	for _, statement := range []string{`ALTER TABLE app_settings RENAME TO app_settings_legacy`, createKeyValueSettingsTable} {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("prepare the key-value settings table: %w", err)
		}
	}
	var present []string
	if err := db.Raw(`SELECT name FROM pragma_table_info('app_settings_legacy')`).Scan(&present).Error; err != nil {
		return fmt.Errorf("inspect the wide settings table: %w", err)
	}
	var selects []string
	for _, setting := range legacySettings {
		if slices.Contains(present, setting.column) {
			selects = append(selects, fmt.Sprintf("SELECT '%s' AS key, %s AS value FROM app_settings_legacy WHERE %s", setting.key, setting.value, setting.condition))
		}
	}
	if len(selects) > 0 {
		if err := copyLegacySettings(db, strings.Join(selects, " UNION ALL ")); err != nil {
			return err
		}
	}
	if err := db.Exec(`DROP TABLE app_settings_legacy`).Error; err != nil {
		return fmt.Errorf("drop the wide settings table: %w", err)
	}
	return nil
}

// copyLegacySettings writes the rows of the union of selects and fails when the table does not hold as many rows as the
// union has.
func copyLegacySettings(db *gorm.DB, copied string) error {
	if err := db.Exec(`INSERT INTO app_settings (key, value, updated_at) SELECT key, value, ` + nowTaiwan + ` FROM (` + copied + `)`).Error; err != nil {
		return fmt.Errorf("copy the settings: %w", err)
	}
	var expected, stored int64
	if err := db.Raw(`SELECT COUNT(*) FROM (` + copied + `)`).Scan(&expected).Error; err != nil {
		return fmt.Errorf("count the settings to copy: %w", err)
	}
	if err := db.Raw(`SELECT COUNT(*) FROM app_settings`).Scan(&stored).Error; err != nil {
		return fmt.Errorf("count the copied settings: %w", err)
	}
	if stored != expected {
		return fmt.Errorf("copied %d settings, expected %d", stored, expected)
	}
	return nil
}
