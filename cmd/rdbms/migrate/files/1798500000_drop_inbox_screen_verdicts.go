package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1798500000 of the end of the screening of unaddressed group messages
type Migrate1798500000 struct {
}

// GetDescription of Migrate
func (*Migrate1798500000) GetDescription() string {
	return "刪除 inbox_screen_verdicts：沒點名擁有者的群組訊息不再初篩，只當上下文"
}

// Up drops inbox_screen_verdicts and its index when they exist.
func (*Migrate1798500000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`DROP INDEX IF EXISTS idx_inbox_screen_verdicts_judged_at`,
			`DROP TABLE IF EXISTS inbox_screen_verdicts`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("drop inbox_screen_verdicts: %w", err)
			}
		}
		return nil
	})
}
