package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796450000 of what resolved an advice
type Migrate1796450000 struct {
}

// GetDescription of Migrate
func (*Migrate1796450000) GetDescription() string {
	return "inbox_advice_batches 加 resolved_by（reeval／todo），既有已解決的列標為 reeval"
}

// Up adds resolved_by unless it exists and names the resolutions that have no name yet: only re-evaluation resolved
// advice before this version.
func (*Migrate1796450000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := ensureColumns(tx, []columnDefinition{{
			table: "inbox_advice_batches", column: "resolved_by",
			definition: "TEXT CHECK (resolved_by IS NULL OR resolved_by IN ('reeval','todo'))",
		}}); err != nil {
			return err
		}
		if err := tx.Exec("UPDATE inbox_advice_batches SET resolved_by = 'reeval' WHERE resolved_at IS NOT NULL AND resolved_by IS NULL").Error; err != nil {
			return fmt.Errorf("name the earlier resolutions: %w", err)
		}
		return nil
	})
}
