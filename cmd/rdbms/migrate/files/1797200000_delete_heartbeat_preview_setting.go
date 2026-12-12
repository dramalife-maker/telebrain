package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1797200000 of the retired calendar preview switch
type Migrate1797200000 struct {
}

// GetDescription of Migrate
func (*Migrate1797200000) GetDescription() string {
	return "行事曆預告併入每日簡報：刪除設定 heartbeat.check_preview"
}

// Up deletes the setting row; there is none when the switch was never saved.
func (*Migrate1797200000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`DELETE FROM app_settings WHERE key = 'heartbeat.check_preview'`).Error; err != nil {
			return fmt.Errorf("delete the calendar preview switch: %w", err)
		}
		return nil
	})
}
