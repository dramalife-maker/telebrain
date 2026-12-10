package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1797000000 of the retired advice sending switch
type Migrate1797000000 struct {
}

// GetDescription of Migrate
func (*Migrate1797000000) GetDescription() string {
	return "建議一鍵代發內建：刪除設定 features.advice_send"
}

// Up deletes the setting row; there is none when the switch was never saved.
func (*Migrate1797000000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`DELETE FROM app_settings WHERE key = 'features.advice_send'`).Error; err != nil {
			return fmt.Errorf("delete the advice sending switch: %w", err)
		}
		return nil
	})
}
