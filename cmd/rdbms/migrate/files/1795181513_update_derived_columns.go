package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Seeder1795181513 of the columns derived from other columns
type Seeder1795181513 struct {
}

// backfills fill the columns added by the column migrations; each statement is safe to run repeatedly.
var backfills = []string{
	`UPDATE todos SET completed_at = updated_at WHERE status = 'done' AND completed_at IS NULL`,
	`UPDATE inbox_advice_batches SET sent_at = updated_at WHERE status = 'sent' AND sent_at IS NULL`,
	`UPDATE inbox_advice_batches
	 SET reeval_watermark = COALESCE((SELECT MAX(source_message_id) FROM inbox_advice_inputs WHERE batch_id = inbox_advice_batches.id), 0),
	     reeval_attempts = 0
	 WHERE status = 'sent' AND reeval_watermark IS NULL`,
}

// GetDescription of Seeder
func (*Seeder1795181513) GetDescription() string { return "回填由其他欄位推得的欄位" }

// Up of Seeder
func (*Seeder1795181513) Up(db *gorm.DB) error {
	for _, statement := range backfills {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("backfill: %w", err)
		}
	}
	return nil
}
