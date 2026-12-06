package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796560000 of the heartbeat notice tables
type Migrate1796560000 struct {
}

// GetDescription of Migrate
func (*Migrate1796560000) GetDescription() string {
	return "新增 heartbeat_notices、heartbeat_deliveries：心跳已提過的紀錄與每日發送筆數"
}

// Up creates the tables and the index unless they exist. Every time is written by the application as Taiwan time with
// +08:00, so string order is time order. heartbeat_notices holds the last report of each (subject, kind), subject being
// "todo:<id>", "advice:<id>" or "preview:<date>"; heartbeat_deliveries has one row per delivered heartbeat message.
func (*Migrate1796560000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`CREATE TABLE IF NOT EXISTS heartbeat_notices (
				subject TEXT NOT NULL CHECK (subject <> ''),
				kind TEXT NOT NULL CHECK (kind IN ('due_soon','overdue','due_today','inbox_stale','stuck','preview')),
				last_notified_at TEXT NOT NULL CHECK (last_notified_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00'),
				PRIMARY KEY (subject, kind)
			) WITHOUT ROWID`,
			`CREATE TABLE IF NOT EXISTS heartbeat_deliveries (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				delivered_at TEXT NOT NULL CHECK (delivered_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00')
			)`,
			`CREATE INDEX IF NOT EXISTS idx_heartbeat_deliveries_at ON heartbeat_deliveries (delivered_at)`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create heartbeat notice tables: %w", err)
			}
		}
		return nil
	})
}
