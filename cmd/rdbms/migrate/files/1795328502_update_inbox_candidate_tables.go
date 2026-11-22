package files

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Migrate1795328502 of the inbox candidate tables
type Migrate1795328502 struct {
}

// TableName of Migrate
func (*Migrate1795328502) TableName() string { return "inbox_candidates" }

// GetDescription of Migrate
func (*Migrate1795328502) GetDescription() string {
	return "inbox_candidates 重建：+08:00 時間、claimed_at 認領欄位與 CHECK、索引；新增 inbox_digest_state"
}

// taiwanInstant converts a candidate time column to Taiwan time with +08:00. The Rust implementation wrote UTC text
// without an offset or RFC 3339 text; SQLite reads both (and text that already carries +08:00) as one instant, so the
// conversion gives the same result when it runs again. Blank and unparsable text give NULL.
func taiwanInstant(column string) string {
	return fmt.Sprintf(`CASE WHEN %[1]s IS NULL OR %[1]s = '' THEN NULL
		ELSE strftime('%%Y-%%m-%%d %%H:%%M:%%S', %[1]s, '+8 hours') || '+08:00' END`, column)
}

func inboxCandidatesRebuild() tableRebuild {
	return tableRebuild{
		table: "inbox_candidates",
		create: `CREATE TABLE inbox_candidates (
			id           INTEGER PRIMARY KEY AUTOINCREMENT,
			chat_id      INTEGER NOT NULL,
			thread_key   TEXT    NOT NULL DEFAULT '' CHECK (thread_key NOT GLOB '*[^0-9]*'),
			message_id   INTEGER NOT NULL,
			label        TEXT    NOT NULL,
			chat_title   TEXT,
			thread_title TEXT,
			message_date TEXT    ` + instantCheck("message_date") + `,
			text         TEXT    NOT NULL DEFAULT '' CHECK (length(text) <= 500),
			status       TEXT    NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'captured', 'dismissed')),
			todo_ref     TEXT    CHECK (todo_ref IS NULL OR (status = 'captured' AND trim(todo_ref) != '')),
			claimed_at   TEXT    CHECK (claimed_at IS NULL OR (status = 'pending' AND claimed_at GLOB ` + instantFormat + `)),
			created_at   TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (created_at GLOB ` + instantFormat + `),
			updated_at   TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (updated_at GLOB ` + instantFormat + `),
			UNIQUE (chat_id, thread_key, message_id)
		)`,
		columns: []string{"id", "chat_id", "thread_key", "message_id", "label", "chat_title", "thread_title", "message_date", "text", "status", "todo_ref", "claimed_at", "created_at", "updated_at"},
		selects: []string{
			"id", "chat_id", "ifnull(thread_key, '')", "message_id", "label", "NULLIF(trim(chat_title), '')", "NULLIF(trim(thread_title), '')",
			taiwanInstant("message_date"), "substr(text, 1, 500)", "status",
			"CASE WHEN status = 'captured' THEN NULLIF(trim(todo_ref), '') END", "NULL",
			"ifnull(" + taiwanInstant("created_at") + ", " + nowTaiwan + ")", "ifnull(" + taiwanInstant("updated_at") + ", " + nowTaiwan + ")",
		},
		after: []string{
			"CREATE INDEX idx_inbox_candidates_pending ON inbox_candidates (created_at DESC, id DESC) WHERE status = 'pending'",
			"CREATE INDEX idx_inbox_candidates_processed ON inbox_candidates (updated_at) WHERE status IN ('captured', 'dismissed')",
		},
	}
}

const inboxDigestStateTable = `CREATE TABLE inbox_digest_state (
	id       INTEGER PRIMARY KEY CHECK (id = 1),
	last_end TEXT    ` + "CHECK (last_end IS NULL OR last_end GLOB " + instantFormat + ")" + `
)`

// Up rebuilds inbox_candidates with Taiwan time, the claim column and its constraints, and creates inbox_digest_state.
// Candidates whose thread key is not a decimal number are listed first and stop the migration before anything changes.
// A database that already has inbox_digest_state is left alone, so it is safe to run repeatedly.
func (*Migrate1795328502) Up(db *gorm.DB) error {
	migrated, err := tableExists(db, "inbox_digest_state")
	if err != nil || migrated {
		return err
	}
	var ids []string
	if err := db.Raw(fmt.Sprintf("SELECT CAST(id AS TEXT) FROM inbox_candidates WHERE thread_key GLOB '*[^0-9]*' ORDER BY id LIMIT %d", maxListedRows)).Scan(&ids).Error; err != nil {
		return fmt.Errorf("check inbox_candidates.thread_key: %w", err)
	}
	if len(ids) > 0 {
		return fmt.Errorf("the inbox candidates cannot be migrated: inbox_candidates: thread_key of row %s is not a number", strings.Join(ids, ", "))
	}
	if err := rebuildTable(db, inboxCandidatesRebuild()); err != nil {
		return err
	}
	if err := db.Exec(inboxDigestStateTable).Error; err != nil {
		return fmt.Errorf("create inbox_digest_state: %w", err)
	}
	return nil
}
