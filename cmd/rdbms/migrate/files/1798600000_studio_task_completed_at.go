package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1798600000 of the time the owner marks a studio task complete
type Migrate1798600000 struct {
}

// GetDescription of Migrate
func (*Migrate1798600000) GetDescription() string {
	return "studio_tasks 加 completed_at：PM 交回報後任務等擁有者標完成；既有的已完成任務補上結束時間"
}

// Up adds studio_tasks.completed_at unless it exists, then sets it to ended_at for every done task that has none. A
// done task without completed_at waits for the owner to mark it complete; only a done task can have one.
func (*Migrate1798600000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := ensureColumns(tx, []columnDefinition{{
			table: "studio_tasks", column: "completed_at",
			definition: "TEXT CHECK (completed_at IS NULL OR (status = 'done' AND completed_at GLOB " + instantFormat + "))",
		}}); err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE studio_tasks SET completed_at = ended_at WHERE status = 'done' AND completed_at IS NULL`).Error; err != nil {
			return fmt.Errorf("mark the done studio tasks complete: %w", err)
		}
		return nil
	})
}
