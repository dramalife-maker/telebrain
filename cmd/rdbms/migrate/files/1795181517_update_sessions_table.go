package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1795181517 of the sessions table shape
type Migrate1795181517 struct {
}

// GetDescription of Migrate
func (*Migrate1795181517) GetDescription() string {
	return "sessions 改為整數識別欄位、id 主鍵、agent 外鍵與 agent_session_id"
}

// integerText is true for text that is an optionally negative decimal integer; %[1]s is the column.
const integerText = `(trim(%[1]s) != '' AND ltrim(%[1]s, '-') != '' AND ltrim(%[1]s, '-') NOT GLOB '*[^0-9]*'
	AND length(%[1]s) - length(ltrim(%[1]s, '-')) <= 1)`

// Up rebuilds sessions in one transaction: integer chat_id and thread_id, an id primary key, a unique
// (chat_id, ifnull(thread_id, 0)) index, agent_session_id, an agent that references agents(name) and is NULL
// when the agent is unknown, and a project_id that is NULL when it names no project. A sessions table that
// already has agent_session_id is left alone; a chat_id or thread_id that is not an integer fails the migration
// and leaves the old table untouched. Of rows that collide on the conversation key only the most recently
// updated one is kept.
func (*Migrate1795181517) Up(db *gorm.DB) error {
	hasNewColumn, err := hasColumn(db, "sessions", "agent_session_id")
	if err != nil {
		return err
	}
	if hasNewColumn {
		return nil
	}
	if err := rejectNonNumericSessions(db); err != nil {
		return err
	}

	return db.Transaction(func(tx *gorm.DB) error {
		statements := []string{
			`CREATE TABLE sessions_new (
				id               INTEGER PRIMARY KEY,
				chat_id          INTEGER NOT NULL,
				thread_id        INTEGER,
				agent_session_id TEXT    NOT NULL,
				agent            TEXT    REFERENCES agents(name) ON UPDATE CASCADE ON DELETE SET NULL,
				project_id       INTEGER REFERENCES projects(id) ON DELETE SET NULL,
				system_prompt    TEXT,
				summary          TEXT,
				updated_at       TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%d %H:%M:%S', 'now', '+8 hours') || '+08:00')
			)`,
			`INSERT INTO sessions_new (chat_id, thread_id, agent_session_id, agent, project_id, system_prompt, summary, updated_at)
			 SELECT CAST(s.chat_id AS INTEGER), CAST(s.thread_id AS INTEGER), s.acp_session_id,
			        CASE WHEN s.agent IN (SELECT name FROM agents) THEN s.agent END,
			        CASE WHEN s.project_id IN (SELECT id FROM projects) THEN s.project_id END, s.system_prompt, s.summary, s.updated_at
			 FROM sessions s
			 WHERE s.rowid = (
			     SELECT c.rowid FROM sessions c
			     WHERE CAST(c.chat_id AS INTEGER) = CAST(s.chat_id AS INTEGER)
			       AND ifnull(CAST(c.thread_id AS INTEGER), 0) = ifnull(CAST(s.thread_id AS INTEGER), 0)
			     ORDER BY datetime(c.updated_at) DESC, c.rowid DESC LIMIT 1)`,
			`DROP TABLE sessions`,
			`ALTER TABLE sessions_new RENAME TO sessions`,
			`CREATE UNIQUE INDEX idx_sessions_conversation ON sessions (chat_id, ifnull(thread_id, 0))`,
		}
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("rebuild sessions: %w", err)
			}
		}
		return nil
	})
}

// rejectNonNumericSessions fails with the first sessions row whose chat_id or thread_id is not an integer.
func rejectNonNumericSessions(db *gorm.DB) error {
	var offenders []struct {
		ChatID   string
		ThreadID *string
	}
	query := fmt.Sprintf(
		`SELECT chat_id, thread_id FROM sessions WHERE NOT %s OR (thread_id IS NOT NULL AND NOT %s) LIMIT 1`,
		fmt.Sprintf(integerText, "chat_id"), fmt.Sprintf(integerText, "thread_id"),
	)
	if err := db.Raw(query).Scan(&offenders).Error; err != nil {
		return fmt.Errorf("check session identifiers: %w", err)
	}
	if len(offenders) == 0 {
		return nil
	}
	thread := "NULL"
	if offenders[0].ThreadID != nil {
		thread = *offenders[0].ThreadID
	}
	return fmt.Errorf("session chat_id %q thread_id %s is not an integer", offenders[0].ChatID, thread)
}
