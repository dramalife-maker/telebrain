package migrate

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

// keyValueVersion is the migration that turns app_settings into key-value rows.
const keyValueVersion = 1796173624

// legacyAppSettingsColumns are the columns of the wide app_settings table as the migrations before keyValueVersion left it.
var legacyAppSettingsColumns = [][2]string{
	{"id", "INTEGER PRIMARY KEY CHECK (id = 1)"},
	{"chat_token", "TEXT NOT NULL DEFAULT ''"},
	{"chat_group_id", "INTEGER NOT NULL DEFAULT 0"},
	{"chat_admin_id", "INTEGER NOT NULL DEFAULT 0"},
	{"chat_home_thread_id", "INTEGER"},
	{"mcp_host", "TEXT NOT NULL DEFAULT '127.0.0.1'"},
	{"mcp_port", "INTEGER NOT NULL DEFAULT 8765"},
	{"mcp_token", "TEXT NOT NULL DEFAULT ''"},
	{"brain_agent", "TEXT NOT NULL DEFAULT 'claude-code'"},
	{"brain_model", "TEXT"},
	{"brain_effort", "TEXT"},
	{"brain_briefing", "TEXT"},
	{"operator_salutation", "TEXT"},
	{"brain_session_reset_after_hours", "INTEGER NOT NULL DEFAULT 6"},
	{"brain_doc_download_retention_hours", "INTEGER NOT NULL DEFAULT 168"},
	{"scheduler_poll_interval_seconds", "INTEGER NOT NULL DEFAULT 30"},
	{"scheduler_max_lateness_minutes", "INTEGER NOT NULL DEFAULT 30"},
	{"inbox_digest_times_json", `TEXT NOT NULL DEFAULT '["12:30","20:00"]'`},
	{"inbox_raw_retention_days", "INTEGER NOT NULL DEFAULT 30"},
	{"inbox_summary_retention_days", "INTEGER NOT NULL DEFAULT 60"},
	{"inbox_processed_retention_days", "INTEGER NOT NULL DEFAULT 7"},
	{"heartbeat_enabled", "INTEGER NOT NULL DEFAULT 0"},
	{"heartbeat_interval_minutes", "INTEGER NOT NULL DEFAULT 30"},
	{"heartbeat_active_hours", "TEXT"},
	{"inbox_user_client_configured", "INTEGER NOT NULL DEFAULT 0"},
	{"inbox_user_client_api_id", "INTEGER"},
	{"inbox_user_client_api_hash", "TEXT NOT NULL DEFAULT ''"},
	{"inbox_advice_enabled", "INTEGER NOT NULL DEFAULT 0"},
	{"onboarding_checklist_dismissed", "INTEGER NOT NULL DEFAULT 0 CHECK (onboarding_checklist_dismissed IN (0, 1))"},
}

// useLegacyAppSettings replaces app_settings with the wide table, leaving out the named columns, so a test can write
// the rows the earlier versions wrote.
func useLegacyAppSettings(ctx context.Context, t *testing.T, db *gorm.DB, without ...string) {
	t.Helper()
	var definitions []string
	for _, column := range legacyAppSettingsColumns {
		if !slices.Contains(without, column[0]) {
			definitions = append(definitions, column[0]+" "+column[1])
		}
	}
	execAll(ctx, t, db, `DROP TABLE app_settings`, `CREATE TABLE app_settings (`+strings.Join(definitions, ", ")+`)`)
}

// versionsThrough are the registered versions up to and including id, for a test of a migration that must not run the
// ones after it.
func versionsThrough(id int64) []Version {
	return slices.DeleteFunc(slices.Clone(versions), func(version Version) bool { return version.ID > id })
}

func upKeyValue(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1796173624{}).Up(tx) })
}

const keyValueRows = `SELECT key || '=' || value FROM app_settings ORDER BY key`

// legacyRow inserts the single wide row; columns lists the columns written, values their SQL literals.
func legacyRow(ctx context.Context, t *testing.T, db *gorm.DB, columns string, values string) {
	t.Helper()
	execAll(ctx, t, db, `INSERT INTO app_settings (id, `+columns+`) VALUES (1, `+values+`)`)
}

// Feature: app_settings 改成 key-value
//
//	Scenario: 新庫的 app_settings 恰有 key、value、updated_at 三欄，key 必須小寫、value 必須是 JSON（settings-sqlite-store: Fresh database）
//	  Given 空的資料庫
//	  When 執行所有遷移，再寫入大寫 key、壞的 JSON 與合法的列
//	  Then 欄位恰為 key、value、updated_at；前兩者被拒絕，合法的列寫得進去
//
// spectra-scenario: settings-sqlite-store / Fresh database
func Test_Migrate_AppSettingsKeyValue_FreshDatabaseHasThreeColumns(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)

	runErr := Run(ctx, db, io.Discard)

	columns := listColumns(ctx, t, db, "app_settings")
	upperErr := db.WithContext(ctx).Exec(`INSERT INTO app_settings (key, value, updated_at) VALUES ('Mcp.Port', '8765', 'x')`).Error
	jsonErr := db.WithContext(ctx).Exec(`INSERT INTO app_settings (key, value, updated_at) VALUES ('mcp.port', 'not json', 'x')`).Error
	emptyErr := db.WithContext(ctx).Exec(`INSERT INTO app_settings (key, value, updated_at) VALUES ('', '1', 'x')`).Error
	validErr := db.WithContext(ctx).Exec(`INSERT INTO app_settings (key, value, updated_at) VALUES ('mcp.port', '8765', 'x')`).Error

	if runErr != nil || len(columns) != 3 || !columns["key"] || !columns["value"] || !columns["updated_at"] {
		t.Fatalf("run %v, columns %v", runErr, columns)
	}
	if upperErr == nil || jsonErr == nil || emptyErr == nil || validErr != nil {
		t.Fatalf("upper %v, json %v, empty %v, valid %v", upperErr, jsonErr, emptyErr, validErr)
	}
}

// Feature: app_settings 改成 key-value
//
//	Scenario: 升級時每個欄位依規則複製到自己的 key：NULL、空白、空機密不存列，其他值（含等於預設的）照存，狀態旗標為 1 才存 true（settings-sqlite-store: Upgrade keeps every value）
//	  Given 一列寬表：token、群組 id、自訂 port、摘要時間、保留天數 0、API id 與 hash、狀態旗標為 1，以及 NULL、空字串與空白的欄位
//	  When 執行遷移
//	  Then 逐 key 的值如預期；沒有列的 key 是 NULL、空字串與空白的那幾個；舊的欄位名不存在；每列都有 +08:00 的 updated_at
//
// spectra-scenario: settings-sqlite-store / Upgrade keeps every value
func Test_Migrate_AppSettingsKeyValue_CopiesEveryColumnByItsRule(t *testing.T) {
	ctx, db := migratedBefore(t, keyValueVersion)
	useLegacyAppSettings(ctx, t, db)
	legacyRow(ctx, t, db, `chat_token, chat_group_id, chat_admin_id, mcp_host, mcp_port, mcp_token, brain_agent, brain_effort, brain_briefing, operator_salutation,
		brain_session_reset_after_hours, brain_doc_download_retention_hours, scheduler_poll_interval_seconds, scheduler_max_lateness_minutes, inbox_digest_times_json,
		inbox_raw_retention_days, inbox_summary_retention_days, inbox_processed_retention_days, heartbeat_enabled, heartbeat_interval_minutes,
		inbox_user_client_configured, inbox_user_client_api_id, inbox_user_client_api_hash, inbox_advice_enabled, onboarding_checklist_dismissed`,
		`'123456:SECRET-TOKEN', -1001, 42, '127.0.0.1', 9100, 'mcp-secret', 'codex', '', '  工作指示  ', ' ',
		12, 168, 77, 12, '["09:00","21:30"]', 0, 60, 7, 1, 5, 1, 12345, 'hash-abc', 0, 1`)

	err := upKeyValue(ctx, db)

	want := []string{
		`brain.agent="codex"`, `brain.briefing="工作指示"`, `brain.doc_download_retention_hours=168`, `brain.session_reset_after_hours=12`,
		`chat.admin_id=42`, `chat.group_id=-1001`, `chat.token="123456:SECRET-TOKEN"`, `heartbeat.enabled=true`, `heartbeat.interval_minutes=5`,
		`inbox.advice_enabled=false`, `inbox.digest_times=["09:00","21:30"]`, `inbox.processed_retention_days=7`, `inbox.raw_retention_days=0`,
		`inbox.summary_retention_days=60`, `inbox.user_client_api_hash="hash-abc"`, `inbox.user_client_api_id=12345`, `mcp.host="127.0.0.1"`,
		`mcp.port=9100`, `mcp.token="mcp-secret"`, `scheduler.max_lateness_minutes=12`, `scheduler.poll_interval_seconds=77`,
		`state.inbox_user_client_configured=true`, `state.onboarding_checklist_dismissed=true`,
	}
	got := readText(ctx, t, db, keyValueRows)
	badStamps := readText(ctx, t, db, `SELECT key FROM app_settings WHERE updated_at NOT GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00'`)
	if err != nil || !slices.Equal(got, want) || len(badStamps) != 0 {
		t.Fatalf("err %v\n got %v\nwant %v\nbad updated_at %v", err, got, want, badStamps)
	}
	if columns := listColumns(ctx, t, db, "app_settings"); len(columns) != 3 || hasTable(ctx, t, db, "app_settings_legacy") {
		t.Fatalf("columns %v, legacy table kept: %v", columns, hasTable(ctx, t, db, "app_settings_legacy"))
	}
}

// Feature: app_settings 改成 key-value
//
//	Scenario: 壞掉的或不合法的舊值不複製，該 key 讀成預設；旗標為 0 不存列（settings-sqlite-store: Upgrade keeps every value）
//	  Given 摘要時間分別是壞 JSON、物件、含數字的陣列，API id 是 0 與超出 int32，旗標為 0
//	  When 各執行一次遷移
//	  Then 這些 key 都沒有列
func Test_Migrate_AppSettingsKeyValue_SkipsValuesThatCannotBeRead_Table(t *testing.T) {
	tests := []struct {
		name, columns, values, key string
	}{
		{"digest times not json", "inbox_digest_times_json", `'not json'`, "inbox.digest_times"},
		{"digest times object", "inbox_digest_times_json", `'{"a":1}'`, "inbox.digest_times"},
		{"digest times with numbers", "inbox_digest_times_json", `'[1,2]'`, "inbox.digest_times"},
		{"api id zero", "inbox_user_client_api_id", `0`, "inbox.user_client_api_id"},
		{"api id too large", "inbox_user_client_api_id", `2147483648`, "inbox.user_client_api_id"},
		{"flags off", "inbox_user_client_configured, onboarding_checklist_dismissed", `0, 0`, "state."},
		{"empty secrets", "chat_token, mcp_token, inbox_user_client_api_hash", `'', '', ''`, "token"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			ctx, db := migratedBefore(t, keyValueVersion)
			useLegacyAppSettings(ctx, t, db)
			legacyRow(ctx, t, db, testCase.columns, testCase.values)

			err := upKeyValue(ctx, db)

			rows := readText(ctx, t, db, `SELECT key FROM app_settings WHERE key LIKE '%`+testCase.key+`%' OR key LIKE '%hash%'`)
			if err != nil || len(rows) != 0 {
				t.Fatalf("err %v, rows %v", err, rows)
			}
		})
	}
}

// Feature: app_settings 改成 key-value
//
//	Scenario: 遷移冪等；沒有列的舊表遷移後仍沒有任何列，設定維持 Empty（settings-sqlite-store: Migration converts the wide app_settings row to key-value rows）
//	  Given 一份已轉換的資料庫，以及另一份舊表沒有任何列的資料庫
//	  When 前者再執行遷移（直接執行與完整執行），後者執行遷移
//	  Then 前者的列不變；後者沒有任何列
func Test_Migrate_AppSettingsKeyValue_IsIdempotentAndKeepsAnEmptyTableEmpty(t *testing.T) {
	ctx, db := migratedBefore(t, keyValueVersion)
	useLegacyAppSettings(ctx, t, db)
	legacyRow(ctx, t, db, `chat_token, mcp_port`, `'t', 9100`)
	if err := upKeyValue(ctx, db); err != nil {
		t.Fatal(err)
	}
	first := readText(ctx, t, db, keyValueRows)

	againErr, runErr := upKeyValue(ctx, db), Run(ctx, db, io.Discard)

	emptyCtx, empty := migratedBefore(t, keyValueVersion)
	useLegacyAppSettings(emptyCtx, t, empty)
	emptyErr := upKeyValue(emptyCtx, empty)

	if againErr != nil || runErr != nil || !slices.Equal(first, readText(ctx, t, db, keyValueRows)) || len(first) == 0 {
		t.Fatalf("again %v, run %v, rows %v", againErr, runErr, first)
	}
	if rows := readText(emptyCtx, t, empty, keyValueRows); emptyErr != nil || len(rows) != 0 {
		t.Fatalf("empty table: err %v, rows %v", emptyErr, rows)
	}
}
