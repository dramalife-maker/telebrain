package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796520000 of the advice outbound table
type Migrate1796520000 struct {
}

// GetDescription of Migrate
func (*Migrate1796520000) GetDescription() string {
	return "新增 inbox_advice_outbound：建議代發紀錄"
}

// Up creates the table and its indexes unless they exist. created_at is written by the application as Taiwan time with
// +08:00, so string order is time order; advice_id becomes NULL when its advice is pruned, which keeps the row for
// rate counting and audit. origin 'auto' and status 'rejected' are reserved for automatic asking.
func (*Migrate1796520000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`CREATE TABLE IF NOT EXISTS inbox_advice_outbound (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				advice_id INTEGER REFERENCES inbox_advice_batches(id) ON DELETE SET NULL,
				origin TEXT NOT NULL CHECK (origin IN ('manual','auto')),
				origin_kind TEXT NOT NULL CHECK (origin_kind IN ('draft','question')),
				text TEXT NOT NULL CHECK (length(text) BETWEEN 1 AND 4096),
				chat_id INTEGER NOT NULL,
				thread_key TEXT NOT NULL DEFAULT '',
				reply_to_message_id INTEGER,
				telegram_message_id INTEGER,
				status TEXT NOT NULL CHECK (status IN ('pending','sent','failed','rejected')),
				error TEXT,
				idempotency_key TEXT,
				created_at TEXT NOT NULL CHECK (length(created_at) = 25 AND created_at LIKE '____-__-__ __:__:__+08:00'),
				CHECK (status <> 'sent' OR telegram_message_id IS NOT NULL)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_inbox_advice_outbound_advice ON inbox_advice_outbound (advice_id, id)`,
			`CREATE INDEX IF NOT EXISTS idx_inbox_advice_outbound_rate ON inbox_advice_outbound (origin, status, created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_inbox_advice_outbound_chat ON inbox_advice_outbound (chat_id, telegram_message_id)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_inbox_advice_outbound_idem ON inbox_advice_outbound (idempotency_key) WHERE idempotency_key IS NOT NULL`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create inbox_advice_outbound: %w", err)
			}
		}
		return nil
	})
}
