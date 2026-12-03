package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796259000 of the brain session record of each sent advice
type Migrate1796259000 struct {
}

// GetDescription of Migrate
func (*Migrate1796259000) GetDescription() string {
	return "每則主動建議的大腦 session 紀錄：inbox_advice_sessions"
}

// adviceSessionsTable holds at most one record per advice; it is deleted with the advice.
const adviceSessionsTable = `CREATE TABLE IF NOT EXISTS inbox_advice_sessions (
    advice_id      INTEGER PRIMARY KEY REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
    agent          TEXT NOT NULL CHECK (length(trim(agent)) > 0),
    acp_session_id TEXT NOT NULL CHECK (length(trim(acp_session_id)) > 0),
    updated_at     TEXT NOT NULL DEFAULT (datetime('now'))
)`

// Up creates the table unless it exists.
func (*Migrate1796259000) Up(db *gorm.DB) error {
	if err := db.Exec(adviceSessionsTable).Error; err != nil {
		return fmt.Errorf("create inbox_advice_sessions: %w", err)
	}
	return nil
}
