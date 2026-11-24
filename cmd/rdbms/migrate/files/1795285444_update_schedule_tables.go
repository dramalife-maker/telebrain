package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1795285444 of the schedules, followups and doc_downloads tables
type Migrate1795285444 struct {
}

// GetDescription of Migrate
func (*Migrate1795285444) GetDescription() string {
	return "schedules、followups、doc_downloads 重建：AUTOINCREMENT、整數識別欄位、+08:00 時間與 CHECK"
}

// instantFormat is the CHECK of a time column: Taiwan time text with its +08:00 offset.
const instantFormat = `'[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00'`

// nowTaiwan is the default of a created_at column.
const nowTaiwan = `(strftime('%Y-%m-%d %H:%M:%S', 'now', '+8 hours') || '+08:00')`

func instantCheck(column string) string {
	return fmt.Sprintf("CHECK (%[1]s IS NULL OR %[1]s GLOB %[2]s)", column, instantFormat)
}

// toTaiwan converts a time column of the Rust implementation (UTC text without an offset) to Taiwan time with
// +08:00; blank, unparsable and already converted text give NULL or stay as they are.
func toTaiwan(column string) string {
	return fmt.Sprintf(`CASE WHEN %[1]s IS NULL OR %[1]s = '' THEN NULL WHEN %[1]s LIKE '%%+08:00' THEN %[1]s
		ELSE strftime('%%Y-%%m-%%d %%H:%%M:%%S', %[1]s, '+8 hours') || '+08:00' END`, column)
}

// toTaiwanOrNow is toTaiwan for a NOT NULL column: a value that cannot be converted becomes the time of the migration.
func toTaiwanOrNow(column string) string {
	return fmt.Sprintf("ifnull(%s, %s)", toTaiwan(column), nowTaiwan)
}

// orNull makes a foreign key column NULL when it names no row of table.
func orNull(column, table string) string {
	return fmt.Sprintf("CASE WHEN %[1]s IN (SELECT id FROM %[2]s) THEN %[1]s END", column, table)
}

// optionalInteger converts a TEXT identifier that may be NULL or blank to an INTEGER or NULL.
func optionalInteger(column string) string {
	return fmt.Sprintf("CASE WHEN %[1]s IS NULL OR trim(%[1]s) = '' THEN NULL ELSE CAST(%[1]s AS INTEGER) END", column)
}

func scheduleRebuilds() []tableRebuild {
	return []tableRebuild{
		{
			table: "schedules",
			create: `CREATE TABLE schedules (
				id                INTEGER PRIMARY KEY AUTOINCREMENT,
				title             TEXT    NOT NULL,
				kind              TEXT    NOT NULL CHECK (kind IN ('static', 'agent')),
				prompt            TEXT    NOT NULL,
				cron              TEXT    NOT NULL,
				is_recurring      INTEGER NOT NULL CHECK (is_recurring IN (0, 1)),
				next_run          TEXT    ` + instantCheck("next_run") + `,
				status            TEXT    NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'done')),
				chat_id           INTEGER NOT NULL,
				message_thread_id INTEGER,
				sphere            TEXT    NOT NULL CHECK (sphere IN ('personal', 'work')),
				project_id        INTEGER REFERENCES projects(id) ON DELETE SET NULL,
				agent_type        TEXT,
				agent_model       TEXT,
				paused_at         TEXT    ` + instantCheck("paused_at") + `,
				last_run_at       TEXT    ` + instantCheck("last_run_at") + `,
				last_result       TEXT    CHECK (last_result IS NULL OR last_result IN ('ok', 'failed', 'skipped')),
				last_error        TEXT,
				created_at        TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (created_at GLOB ` + instantFormat + `)
			)`,
			columns: []string{"id", "title", "kind", "prompt", "cron", "is_recurring", "next_run", "status", "chat_id", "message_thread_id", "sphere", "project_id", "agent_type", "agent_model", "paused_at", "last_run_at", "last_result", "last_error", "created_at"},
			selects: []string{"id", "title", "kind", "prompt", "cron", "CASE WHEN is_recurring != 0 THEN 1 ELSE 0 END", toTaiwan("next_run"), "status", "CAST(chat_id AS INTEGER)", optionalInteger("message_thread_id"), "sphere", orNull("project_id", "projects"), "agent_type", "agent_model", toTaiwan("paused_at"), toTaiwan("last_run_at"), "last_result", "last_error", toTaiwanOrNow("created_at")},
			after:   []string{"CREATE INDEX idx_schedules_due ON schedules (next_run, id) WHERE status = 'active' AND paused_at IS NULL AND next_run IS NOT NULL"},
		},
		{
			table: "followups",
			create: `CREATE TABLE followups (
				id                INTEGER PRIMARY KEY AUTOINCREMENT,
				title             TEXT    NOT NULL,
				prompt            TEXT    NOT NULL,
				chat_id           INTEGER NOT NULL,
				message_thread_id INTEGER,
				agent_type        TEXT    NOT NULL,
				agent_model       TEXT,
				project_id        INTEGER REFERENCES projects(id) ON DELETE SET NULL,
				next_run          TEXT    NOT NULL CHECK (next_run GLOB ` + instantFormat + `),
				interval_seconds  INTEGER NOT NULL DEFAULT 300,
				attempt_count     INTEGER NOT NULL DEFAULT 0,
				status            TEXT    NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'done', 'abandoned')),
				result_summary    TEXT,
				brain_notified    INTEGER NOT NULL DEFAULT 0 CHECK (brain_notified IN (0, 1)),
				created_at        TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (created_at GLOB ` + instantFormat + `)
			)`,
			columns: []string{"id", "title", "prompt", "chat_id", "message_thread_id", "agent_type", "agent_model", "project_id", "next_run", "interval_seconds", "attempt_count", "status", "result_summary", "brain_notified", "created_at"},
			selects: []string{"id", "title", "prompt", "CAST(chat_id AS INTEGER)", optionalInteger("message_thread_id"), "agent_type", "agent_model", orNull("project_id", "projects"), toTaiwanOrNow("next_run"), "interval_seconds", "attempt_count", "status", "result_summary", "CASE WHEN brain_notified != 0 THEN 1 ELSE 0 END", toTaiwanOrNow("created_at")},
			after: []string{
				"CREATE INDEX idx_followups_due ON followups (next_run) WHERE status = 'active'",
				"CREATE INDEX idx_followups_pending_notify ON followups (id) WHERE status = 'done' AND brain_notified = 0",
			},
		},
		{
			table: "doc_downloads",
			create: `CREATE TABLE doc_downloads (
				id            INTEGER PRIMARY KEY AUTOINCREMENT,
				chat_id       INTEGER NOT NULL,
				thread_id     INTEGER,
				message_id    TEXT    NOT NULL,
				file_name     TEXT    NOT NULL,
				absolute_path TEXT    NOT NULL,
				tg_file_id    TEXT    NOT NULL,
				downloaded_at TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (downloaded_at GLOB ` + instantFormat + `),
				deleted       INTEGER NOT NULL DEFAULT 0 CHECK (deleted IN (0, 1)),
				deleted_at    TEXT    ` + instantCheck("deleted_at") + `
			)`,
			columns: []string{"id", "chat_id", "thread_id", "message_id", "file_name", "absolute_path", "tg_file_id", "downloaded_at", "deleted", "deleted_at"},
			selects: []string{"id", "CAST(chat_id AS INTEGER)", optionalInteger("thread_id"), "message_id", "file_name", "absolute_path", "tg_file_id", toTaiwanOrNow("downloaded_at"), "CASE WHEN deleted != 0 THEN 1 ELSE 0 END", toTaiwan("deleted_at")},
			after:   []string{"CREATE INDEX idx_doc_downloads_pending ON doc_downloads (downloaded_at) WHERE deleted = 0"},
		},
	}
}

// identifierColumns are the TEXT identifier columns of the Rust implementation that must hold integers.
var identifierColumns = map[string][]string{
	"schedules":     {"chat_id", "message_thread_id"},
	"followups":     {"chat_id", "message_thread_id"},
	"doc_downloads": {"chat_id", "thread_id"},
}

// Up rebuilds schedules, followups and doc_downloads with AUTOINCREMENT ids, INTEGER chat and thread identifiers,
// Taiwan time text with +08:00 (UTC text without an offset is converted) and CHECK constraints on the time,
// enumerated and boolean columns; a project_id that names no project becomes NULL and schedules.template_id is
// dropped. A table whose chat_id is already INTEGER is left alone, so it is safe to run repeatedly. A chat or
// thread identifier that is not an integer fails the migration.
func (*Migrate1795285444) Up(db *gorm.DB) error {
	for _, plan := range scheduleRebuilds() {
		rebuilt, err := isRebuilt(db, plan.table)
		if err != nil {
			return err
		}
		if rebuilt {
			continue
		}
		if err := rejectNonNumericIdentifiers(db, plan.table, identifierColumns[plan.table]); err != nil {
			return err
		}
		if err := rebuildTable(db, plan); err != nil {
			return err
		}
	}
	return nil
}

// isRebuilt reports whether table already has the INTEGER chat_id of the new shape.
func isRebuilt(db *gorm.DB, table string) (bool, error) {
	var types []string
	if err := db.Raw("SELECT type FROM pragma_table_info(?) WHERE name = 'chat_id'", table).Scan(&types).Error; err != nil {
		return false, fmt.Errorf("inspect %s: %w", table, err)
	}
	return len(types) == 1 && types[0] == "INTEGER", nil
}

// rejectNonNumericIdentifiers fails with the id of the first row whose identifier columns are not integers.
func rejectNonNumericIdentifiers(db *gorm.DB, table string, columns []string) error {
	for index, column := range columns {
		condition := fmt.Sprintf("NOT %s", fmt.Sprintf(integerText, column))
		if index > 0 {
			condition = fmt.Sprintf("%[1]s IS NOT NULL AND trim(%[1]s) != '' AND NOT %s", column, fmt.Sprintf(integerText, column))
		}
		var ids []int64
		if err := db.Raw(fmt.Sprintf("SELECT id FROM %s WHERE %s LIMIT 1", table, condition)).Scan(&ids).Error; err != nil {
			return fmt.Errorf("check %s.%s: %w", table, column, err)
		}
		if len(ids) > 0 {
			return fmt.Errorf("%s row %d: %s is not an integer", table, ids[0], column)
		}
	}
	return nil
}
