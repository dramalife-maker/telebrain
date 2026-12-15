package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1797500000 of the title of the inbox candidates
type Migrate1797500000 struct {
}

// GetDescription of Migrate
func (*Migrate1797500000) GetDescription() string {
	return "inbox_candidates 加 title：分類器給的待辦短標題"
}

// Up adds the column when it is not there yet. Existing candidates keep it NULL.
func (*Migrate1797500000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := ensureColumns(tx, []columnDefinition{
			{"inbox_candidates", "title", "TEXT CHECK (title IS NULL OR (length(title) BETWEEN 1 AND 40 AND title = trim(title)))"},
		}); err != nil {
			return fmt.Errorf("add the title of the inbox candidates: %w", err)
		}
		return nil
	})
}
