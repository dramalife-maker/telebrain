package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1798900000 of the Telegram message that shows the studio decisions that wait
type Migrate1798900000 struct {
}

// GetDescription of Migrate
func (*Migrate1798900000) GetDescription() string {
	return "新增 studio_decision_notice：Telegram 上那一則「工作室有決定在等你」，最多一列"
}

// studioDecisionNoticeTable holds at most one row: the message in the home chat that shows the waiting studio decisions,
// and what it was last made to show. Without a row no message stands.
const studioDecisionNoticeTable = `
CREATE TABLE IF NOT EXISTS studio_decision_notice (
  id         INTEGER PRIMARY KEY CHECK (id = 1),
  chat_id    INTEGER NOT NULL CHECK (chat_id <> 0),
  message_id INTEGER NOT NULL CHECK (message_id > 0),
  shown_json TEXT NOT NULL CHECK (json_valid(shown_json) AND json_type(shown_json) = 'object'),
  sent_at    TEXT NOT NULL CHECK (sent_at GLOB ` + instantFormat + `)
);
`

// Up creates studio_decision_notice unless it exists.
func (*Migrate1798900000) Up(db *gorm.DB) error {
	if err := db.Exec(studioDecisionNoticeTable).Error; err != nil {
		return fmt.Errorf("create studio_decision_notice: %w", err)
	}
	return nil
}
