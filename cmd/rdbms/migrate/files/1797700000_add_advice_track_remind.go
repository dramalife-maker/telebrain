package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1797700000 of the next reminder of a tracked advice
type Migrate1797700000 struct {
}

// GetDescription of Migrate
func (*Migrate1797700000) GetDescription() string {
	return "inbox_advice_batches 加 track_next_remind_at：追蹤中的建議下一次提醒的時間"
}

// Up adds track_next_remind_at unless it exists: the next reminder of an open advice of kind track, +08:00; NULL for any
// other advice. Existing rows keep NULL.
func (*Migrate1797700000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := ensureColumns(tx, []columnDefinition{
			{table: "inbox_advice_batches", column: "track_next_remind_at", definition: "TEXT CHECK (track_next_remind_at IS NULL OR track_next_remind_at GLOB " + instantFormat + ")"},
		}); err != nil {
			return fmt.Errorf("add the next reminder of a tracked advice: %w", err)
		}
		return tx.Exec(`CREATE INDEX IF NOT EXISTS idx_inbox_advice_track_remind ON inbox_advice_batches (track_next_remind_at) WHERE track_next_remind_at IS NOT NULL`).Error
	})
}
