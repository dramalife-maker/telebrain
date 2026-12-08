package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796580000 of the habit learning tables
type Migrate1796580000 struct {
}

// GetDescription of Migrate
func (*Migrate1796580000) GetDescription() string {
	return "習慣學習：新增 inbox_owner_decisions、inbox_habit_proposals，memories 加 habit_chat_id"
}

// Up creates the tables, the indexes and the column unless they exist. Times are Taiwan time with +08:00, so string
// order is time order. inbox_owner_decisions has one row per owner action on an advice and keeps its own source chat;
// inbox_habit_proposals has one row per proposed habit. memories.habit_chat_id is the source chat a habit applies to,
// NULL for every chat; it is unrelated to memories.chat_id, which is TEXT.
func (*Migrate1796580000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`CREATE TABLE IF NOT EXISTS inbox_owner_decisions (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				advice_id INTEGER REFERENCES inbox_advice_batches(id) ON DELETE SET NULL,
				source_chat_id INTEGER NOT NULL,
				source_chat_title TEXT,
				action TEXT NOT NULL CHECK (action IN ('dismiss','restore','kind','todo','memo','send','answer')),
				detail TEXT CHECK (detail IS NULL OR json_valid(detail)),
				created_at TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_inbox_owner_decisions_at ON inbox_owner_decisions (created_at)`,
			`CREATE TABLE IF NOT EXISTS inbox_habit_proposals (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				run_date TEXT NOT NULL CHECK (length(run_date)=10 AND date(run_date) IS run_date),
				slot INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 5),
				text TEXT NOT NULL CHECK (length(text) BETWEEN 1 AND 60),
				reason TEXT NOT NULL CHECK (length(reason) <= 120),
				chat_id INTEGER, chat_title TEXT,
				replaces_memory_id INTEGER,
				status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','adopted','rejected','expired')),
				decided_at TEXT CHECK (decided_at IS NULL OR decided_at GLOB ` + instantFormat + `),
				message_chat_id INTEGER, message_id INTEGER,
				created_at TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
				CHECK ((message_chat_id IS NULL) = (message_id IS NULL)),
				CHECK ((status='pending') = (decided_at IS NULL) OR status='expired'),
				UNIQUE (run_date, slot)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_habit_proposals_pending ON inbox_habit_proposals (id) WHERE status='pending'`,
			`CREATE INDEX IF NOT EXISTS idx_habit_proposals_rejected ON inbox_habit_proposals (decided_at) WHERE status='rejected'`,
			`CREATE INDEX IF NOT EXISTS idx_habit_proposals_msg ON inbox_habit_proposals (message_chat_id, message_id)`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create habit learning tables: %w", err)
			}
		}
		return ensureColumns(tx, []columnDefinition{{table: "memories", column: "habit_chat_id", definition: "INTEGER"}})
	})
}
