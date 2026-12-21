package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1798400000 of the screening verdicts of unaddressed group messages
type Migrate1798400000 struct {
}

// GetDescription of Migrate
func (*Migrate1798400000) GetDescription() string {
	return "新增 inbox_screen_verdicts：沒點名擁有者的群組訊息初篩結果（相關才進建議分析）"
}

// Up creates inbox_screen_verdicts unless it exists. One row per message of a chat; relevant is 1 when the screening
// judged the message to concern the owner. judged_at is Taiwan time with +08:00, so string order is time order.
func (*Migrate1798400000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			`CREATE TABLE IF NOT EXISTS inbox_screen_verdicts (
				chat_id    INTEGER NOT NULL,
				message_id INTEGER NOT NULL CHECK (message_id > 0),
				relevant   INTEGER NOT NULL CHECK (relevant IN (0,1)),
				judged_at  TEXT    NOT NULL CHECK (judged_at GLOB ` + instantFormat + `),
				PRIMARY KEY (chat_id, message_id)
			) WITHOUT ROWID`,
			`CREATE INDEX IF NOT EXISTS idx_inbox_screen_verdicts_judged_at ON inbox_screen_verdicts (judged_at)`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create inbox_screen_verdicts: %w", err)
			}
		}
		return nil
	})
}
