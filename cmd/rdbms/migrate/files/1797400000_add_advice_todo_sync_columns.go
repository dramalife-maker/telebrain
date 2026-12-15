package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1797400000 of the sync record of the advice todo links
type Migrate1797400000 struct {
}

// GetDescription of Migrate
func (*Migrate1797400000) GetDescription() string {
	return "inbox_advice_todos 加 auto_content、auto_synced_at：上次由建議自動寫入的待辦內文與時間"
}

// Up adds the two columns that are not there yet; a row has both or neither. Existing links keep them NULL.
func (*Migrate1797400000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := ensureColumns(tx, []columnDefinition{
			{"inbox_advice_todos", "auto_content", "TEXT"},
			{"inbox_advice_todos", "auto_synced_at", "TEXT CHECK ((auto_content IS NULL) = (auto_synced_at IS NULL))"},
		}); err != nil {
			return fmt.Errorf("add the sync record of the advice todo links: %w", err)
		}
		return nil
	})
}
