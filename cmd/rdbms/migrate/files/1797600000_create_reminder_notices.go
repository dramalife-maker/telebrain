package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1797600000 of the tables of the reminder delivery
type Migrate1797600000 struct {
}

// GetDescription of Migrate
func (*Migrate1797600000) GetDescription() string {
	return "新增 reminder_notices、held_notices：各來源最後一次提醒的對象，與安靜時段內留著的通知"
}

// Up creates the tables unless they exist. Every time is written by the application as Taiwan time with +08:00, so
// string order is time order. reminder_notices holds the last reminder of each (subject, source); held_notices holds
// the plain notices kept outside the reminder hours, their subjects joined by spaces.
func (*Migrate1797600000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`CREATE TABLE IF NOT EXISTS reminder_notices (
				subject TEXT NOT NULL CHECK (subject <> ''),
				source TEXT NOT NULL CHECK (source IN ('heartbeat','advice','digest','auto_ask','habits')),
				reminded_at TEXT NOT NULL CHECK (reminded_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00'),
				PRIMARY KEY (subject, source)
			) WITHOUT ROWID`,
			`CREATE INDEX IF NOT EXISTS idx_reminder_notices_at ON reminder_notices (reminded_at)`,
			`CREATE TABLE IF NOT EXISTS held_notices (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				source TEXT NOT NULL CHECK (source IN ('heartbeat','advice','digest','auto_ask','habits')),
				subjects TEXT NOT NULL DEFAULT '',
				text TEXT NOT NULL CHECK (text <> ''),
				pause INTEGER NOT NULL DEFAULT 0 CHECK (pause IN (0, 1)),
				held_at TEXT NOT NULL CHECK (held_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00')
			)`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create reminder tables: %w", err)
			}
		}
		return nil
	})
}
