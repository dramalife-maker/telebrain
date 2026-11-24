package files

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Migrate1795352965 of the inbox advice tables
type Migrate1795352965 struct {
}

// TableName of Migrate
func (*Migrate1795352965) TableName() string { return "inbox_advice_batches" }

// GetDescription of Migrate
func (*Migrate1795352965) GetDescription() string {
	return "inbox_advice_batches、inputs、messages 重建：+08:00 時間、狀態與欄位 CHECK、局部與唯一索引"
}

// advicePendingNow is the retry time that makes a batch due at once.
const advicePendingNow = "'1970-01-01 08:00:00+08:00'"

// adviceMigrated is what the rebuilt batches table contains and the legacy one does not.
const adviceMigrated = "dismissed_at IS NULL OR resolved_at IS NULL"

func inboxAdviceBatchesRebuild() tableRebuild {
	columns := []string{
		"id", "source_chat_id", "source_thread_key", "source_chat_title", "source_thread_title", "input_snapshot", "result_json", "status",
		"analysis_attempts", "delivery_attempts", "next_attempt_at", "last_error", "home_chat_id", "home_thread_id", "sent_message_id", "sent_at",
		"dismissed_at", "resolved_at", "reeval_watermark", "reeval_attempts", "reeval_next_attempt_at", "proposal_json", "answers_json", "todo_ref",
		"created_at", "updated_at",
	}
	return tableRebuild{
		table: "inbox_advice_batches",
		create: `CREATE TABLE inbox_advice_batches (
			id                     INTEGER PRIMARY KEY AUTOINCREMENT,
			source_chat_id         INTEGER NOT NULL,
			source_thread_key      TEXT    NOT NULL DEFAULT '' CHECK (source_thread_key NOT GLOB '*[^0-9]*'),
			source_chat_title      TEXT,
			source_thread_title    TEXT,
			input_snapshot         TEXT    NOT NULL,
			result_json            TEXT    ` + jsonCheck("result_json", true) + `,
			status                 TEXT    NOT NULL DEFAULT 'pending_analysis'
			                       CHECK (status IN ('pending_analysis', 'ignored', 'ready', 'sent', 'failed', 'expired')),
			analysis_attempts      INTEGER NOT NULL DEFAULT 0 CHECK (analysis_attempts >= 0),
			delivery_attempts      INTEGER NOT NULL DEFAULT 0 CHECK (delivery_attempts >= 0),
			next_attempt_at        TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (next_attempt_at GLOB ` + instantFormat + `),
			last_error             TEXT,
			home_chat_id           INTEGER NOT NULL,
			home_thread_id         INTEGER,
			sent_message_id        INTEGER,
			sent_at                TEXT    ` + instantCheck("sent_at") + `,
			dismissed_at           TEXT    ` + instantCheck("dismissed_at") + `,
			resolved_at            TEXT    ` + instantCheck("resolved_at") + `,
			reeval_watermark       INTEGER,
			reeval_attempts        INTEGER NOT NULL DEFAULT 0 CHECK (reeval_attempts BETWEEN 0 AND 3),
			reeval_next_attempt_at TEXT    ` + instantCheck("reeval_next_attempt_at") + `,
			proposal_json          TEXT    ` + jsonCheck("proposal_json", true) + `,
			answers_json           TEXT    ` + jsonCheck("answers_json", true) + `,
			todo_ref               TEXT    CHECK (todo_ref IS NULL OR trim(todo_ref) != ''),
			created_at             TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (created_at GLOB ` + instantFormat + `),
			updated_at             TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (updated_at GLOB ` + instantFormat + `),
			CHECK (status != 'ready' OR result_json IS NOT NULL),
			CHECK (status != 'sent' OR (sent_at IS NOT NULL AND sent_message_id IS NOT NULL)),
			CHECK (` + adviceMigrated + `)
		)`,
		columns: columns,
		selects: columns,
		after: []string{
			"CREATE INDEX idx_inbox_advice_due ON inbox_advice_batches (next_attempt_at, created_at) WHERE status IN ('pending_analysis', 'ready')",
			"CREATE INDEX idx_inbox_advice_open ON inbox_advice_batches (source_chat_id, source_thread_key, sent_at DESC, id DESC) WHERE status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL",
			"CREATE UNIQUE INDEX ux_inbox_advice_delivery ON inbox_advice_batches (home_chat_id, ifnull(home_thread_id, 0), sent_message_id) WHERE status = 'sent'",
		},
	}
}

const (
	inboxAdviceInputsTable = `CREATE TABLE inbox_advice_inputs (
		batch_id          INTEGER NOT NULL REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
		source_chat_id    INTEGER NOT NULL,
		source_thread_key TEXT    NOT NULL DEFAULT '' CHECK (source_thread_key NOT GLOB '*[^0-9]*'),
		source_message_id INTEGER NOT NULL,
		created_at        TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (created_at GLOB ` + instantFormat + `),
		PRIMARY KEY (source_chat_id, source_thread_key, source_message_id)
	)`
	inboxAdviceMessagesTable = `CREATE TABLE inbox_advice_messages (
		id                  INTEGER PRIMARY KEY AUTOINCREMENT,
		advice_id           INTEGER NOT NULL REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
		role                TEXT    NOT NULL CHECK (role IN ('user', 'brain')),
		text                TEXT    NOT NULL,
		via                 TEXT    NOT NULL CHECK (via IN ('telegram', 'console')),
		chat_id             INTEGER NOT NULL,
		thread_id           INTEGER,
		telegram_message_id INTEGER,
		created_at          TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (created_at GLOB ` + instantFormat + `)
	)`
)

// adviceInstantColumns are the time columns of the legacy tables, per table; created_at and updated_at of the batches
// and the retry time fall back to a value, the others to NULL.
var adviceInstantColumns = []instantColumn{
	{"inbox_advice_batches", "created_at"}, {"inbox_advice_batches", "updated_at"}, {"inbox_advice_batches", "next_attempt_at"},
	{"inbox_advice_batches", "sent_at"}, {"inbox_advice_batches", "dismissed_at"}, {"inbox_advice_batches", "resolved_at"},
	{"inbox_advice_batches", "reeval_next_attempt_at"}, {"inbox_advice_inputs", "created_at"}, {"inbox_advice_messages", "created_at"},
}

// adviceFallbacks is what a time that cannot be read becomes: a value for the NOT NULL columns, NULL for the others.
var adviceFallbacks = map[string]string{"created_at": nowTaiwan, "updated_at": nowTaiwan, "next_attempt_at": advicePendingNow}

// convertAdviceInstants rewrites the time columns to Taiwan time with +08:00 in place.
func convertAdviceInstants(db *gorm.DB) error {
	for _, target := range adviceInstantColumns {
		fallback := "NULL"
		if value, notNull := adviceFallbacks[target.column]; notNull {
			fallback = value
		}
		statement := fmt.Sprintf("UPDATE %[1]s SET %[2]s = ifnull(%[3]s, %[4]s)", target.table, target.column, taiwanInstant(target.column), fallback)
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("convert %s.%s: %w", target.table, target.column, err)
		}
	}
	return nil
}

// adviceCorrections fix the legacy rows the new constraints would refuse, in this order.
var adviceCorrections = []string{
	`UPDATE inbox_advice_batches SET status = 'expired', last_error = 'migrated: missing or invalid result_json'
	 WHERE status = 'ready' AND NOT ifnull(json_valid(NULLIF(trim(result_json), '')), 0)`,
	`UPDATE inbox_advice_batches SET status = 'expired', last_error = 'migrated: sent without message id or time'
	 WHERE status = 'sent' AND (sent_message_id IS NULL OR sent_at IS NULL)`,
	`UPDATE inbox_advice_batches SET dismissed_at = NULL WHERE resolved_at IS NOT NULL`,
	`UPDATE inbox_advice_batches SET
		result_json   = CASE WHEN json_valid(NULLIF(trim(result_json), ''))   THEN result_json END,
		proposal_json = CASE WHEN json_valid(NULLIF(trim(proposal_json), '')) THEN proposal_json END,
		answers_json  = CASE WHEN json_valid(NULLIF(trim(answers_json), ''))  THEN answers_json END,
		todo_ref = NULLIF(trim(todo_ref), ''),
		source_thread_key = ifnull(source_thread_key, ''),
		analysis_attempts = max(analysis_attempts, 0), delivery_attempts = max(delivery_attempts, 0),
		reeval_attempts = min(max(reeval_attempts, 0), 3)`,
	`DELETE FROM inbox_advice_messages WHERE telegram_message_id IS NOT NULL
	 AND id NOT IN (SELECT min(id) FROM inbox_advice_messages WHERE telegram_message_id IS NOT NULL GROUP BY chat_id, telegram_message_id)`,
}

// checkAdviceRows lists the rows the migration cannot repair and stops before anything changes.
func checkAdviceRows(db *gorm.DB) error {
	checks := []struct{ name, query string }{
		{"inbox_advice_batches.source_thread_key is not a number in row", fmt.Sprintf("SELECT CAST(id AS TEXT) FROM inbox_advice_batches WHERE source_thread_key GLOB '*[^0-9]*' ORDER BY id LIMIT %d", maxListedRows)},
		{"inbox_advice_inputs.source_thread_key is not a number in row", fmt.Sprintf("SELECT CAST(rowid AS TEXT) FROM inbox_advice_inputs WHERE source_thread_key GLOB '*[^0-9]*' ORDER BY rowid LIMIT %d", maxListedRows)},
		{"inbox_advice_batches delivered the same home message twice: row", fmt.Sprintf(
			`SELECT CAST(id AS TEXT) FROM inbox_advice_batches WHERE status = 'sent' AND sent_message_id IS NOT NULL
			 AND (home_chat_id, ifnull(home_thread_id, 0), sent_message_id) IN
			   (SELECT home_chat_id, ifnull(home_thread_id, 0), sent_message_id FROM inbox_advice_batches WHERE status = 'sent' AND sent_message_id IS NOT NULL
			    GROUP BY home_chat_id, ifnull(home_thread_id, 0), sent_message_id HAVING count(*) > 1) ORDER BY id LIMIT %d`, maxListedRows)},
	}
	for _, check := range checks {
		var ids []string
		if err := db.Raw(check.query).Scan(&ids).Error; err != nil {
			return fmt.Errorf("check the advice tables: %w", err)
		}
		if len(ids) > 0 {
			return fmt.Errorf("the advice tables cannot be migrated: %s %s", check.name, strings.Join(ids, ", "))
		}
	}
	return nil
}

// Up rebuilds the three advice tables with Taiwan time, constraints and indexes. The legacy rows are converted in place
// first (times, statuses, blank values, duplicated discussion messages), the children are set aside while the parent
// is rebuilt, and orphan inputs and messages are dropped. Thread keys that are not numbers and a home message that two
// sent batches claim are listed first and stop the migration before anything changes. A database that already has the
// new batches table is left alone, so it is safe to run repeatedly.
func (*Migrate1795352965) Up(db *gorm.DB) error {
	var definition []string
	if err := db.Raw("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'inbox_advice_batches'").Scan(&definition).Error; err != nil {
		return fmt.Errorf("look at inbox_advice_batches: %w", err)
	}
	if len(definition) == 0 || strings.Contains(definition[0], adviceMigrated) {
		return nil
	}
	if err := checkAdviceRows(db); err != nil {
		return err
	}
	if err := convertAdviceInstants(db); err != nil {
		return err
	}
	for _, statement := range adviceCorrections {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("repair the advice tables: %w", err)
		}
	}

	highWater, hasHighWater, err := sequenceOf(db, "inbox_advice_messages")
	if err != nil {
		return err
	}
	for _, statement := range []string{
		"CREATE TABLE inbox_advice_inputs_stash AS SELECT * FROM inbox_advice_inputs WHERE batch_id IN (SELECT id FROM inbox_advice_batches)",
		"CREATE TABLE inbox_advice_messages_stash AS SELECT * FROM inbox_advice_messages WHERE advice_id IN (SELECT id FROM inbox_advice_batches)",
		"DROP TABLE inbox_advice_inputs",
		"DROP TABLE inbox_advice_messages",
	} {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("set the advice children aside: %w", err)
		}
	}
	if err := rebuildTable(db, inboxAdviceBatchesRebuild()); err != nil {
		return err
	}
	for _, statement := range []string{
		inboxAdviceInputsTable,
		"INSERT INTO inbox_advice_inputs (batch_id, source_chat_id, source_thread_key, source_message_id, created_at) SELECT batch_id, source_chat_id, source_thread_key, source_message_id, created_at FROM inbox_advice_inputs_stash",
		"DROP TABLE inbox_advice_inputs_stash",
		"CREATE INDEX idx_inbox_advice_inputs_batch ON inbox_advice_inputs (batch_id, source_message_id)",
		inboxAdviceMessagesTable,
		"INSERT INTO inbox_advice_messages (id, advice_id, role, text, via, chat_id, thread_id, telegram_message_id, created_at) SELECT id, advice_id, role, text, via, chat_id, thread_id, telegram_message_id, created_at FROM inbox_advice_messages_stash",
		"DROP TABLE inbox_advice_messages_stash",
		"CREATE INDEX idx_inbox_advice_messages_thread ON inbox_advice_messages (advice_id, id)",
		"CREATE UNIQUE INDEX ux_inbox_advice_messages_tg ON inbox_advice_messages (chat_id, telegram_message_id) WHERE telegram_message_id IS NOT NULL",
	} {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("rebuild the advice children: %w", err)
		}
	}
	if hasHighWater {
		if err := keepSequence(db, "inbox_advice_messages", highWater); err != nil {
			return err
		}
	}
	for _, table := range []string{"inbox_advice_batches", "inbox_advice_inputs", "inbox_advice_messages"} {
		if err := checkForeignKeys(db, table); err != nil {
			return err
		}
	}
	return nil
}
