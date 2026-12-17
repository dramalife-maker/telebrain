package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1797800000 of the usage of every AI turn
type Migrate1797800000 struct {
}

// GetDescription of Migrate
func (*Migrate1797800000) GetDescription() string {
	return "新增 ai_runs：每次 AI 回合一筆用量（用途、後端、耗時、成敗、token、工具呼叫次數）"
}

// Up creates ai_runs unless it exists. ended_at is Taiwan time with +08:00, so string order is time order. Token
// columns are NULL when the backend did not report them; input_tokens excludes cache reads. schedule_id and
// schedule_title are set only for kind schedule.
func (*Migrate1797800000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`CREATE TABLE IF NOT EXISTS ai_runs (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				ended_at TEXT NOT NULL CHECK (ended_at GLOB ` + instantFormat + `),
				kind TEXT NOT NULL CHECK (kind <> ''),
				schedule_id INTEGER,
				schedule_title TEXT,
				agent TEXT NOT NULL DEFAULT '',
				model TEXT NOT NULL DEFAULT '',
				effort TEXT NOT NULL DEFAULT '',
				duration_ms INTEGER NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
				ok INTEGER NOT NULL CHECK (ok IN (0, 1)),
				input_tokens INTEGER CHECK (input_tokens IS NULL OR input_tokens >= 0),
				output_tokens INTEGER CHECK (output_tokens IS NULL OR output_tokens >= 0),
				cache_read_tokens INTEGER CHECK (cache_read_tokens IS NULL OR cache_read_tokens >= 0),
				cache_write_tokens INTEGER CHECK (cache_write_tokens IS NULL OR cache_write_tokens >= 0),
				tool_calls INTEGER NOT NULL DEFAULT 0 CHECK (tool_calls >= 0)
			)`,
			`CREATE INDEX IF NOT EXISTS idx_ai_runs_ended_at ON ai_runs (ended_at)`,
			`CREATE INDEX IF NOT EXISTS idx_ai_runs_kind_ended_at ON ai_runs (kind, ended_at)`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create ai_runs: %w", err)
			}
		}
		return nil
	})
}
