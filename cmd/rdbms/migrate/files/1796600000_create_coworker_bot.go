package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796600000 of the coworker group columns and questions
type Migrate1796600000 struct {
}

// GetDescription of Migrate
func (*Migrate1796600000) GetDescription() string {
	return "同事群組：chat_allowed 加 kind、memory_tags_json，新增 coworker_questions"
}

// Up adds the columns, the table and the indexes unless they exist. coworker_questions has one row per question a coworker
// group forwarded to the owner; notice_chat_id and notice_message_id are the home message about it. Times are Taiwan time
// with +08:00, so string order is time order.
func (*Migrate1796600000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := ensureColumns(tx, []columnDefinition{
			{table: "chat_allowed", column: "kind", definition: "TEXT NOT NULL DEFAULT 'trusted' CHECK (kind IN ('trusted','coworker'))"},
			{table: "chat_allowed", column: "memory_tags_json", definition: "TEXT CHECK (memory_tags_json IS NULL OR (json_valid(memory_tags_json) AND json_type(memory_tags_json)='array' AND json_array_length(memory_tags_json) <= 10))"},
		}); err != nil {
			return err
		}
		for _, statement := range []string{
			`CREATE TABLE IF NOT EXISTS coworker_questions (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				chat_id INTEGER NOT NULL, thread_id INTEGER,
				asker_name TEXT NOT NULL CHECK (length(asker_name) BETWEEN 1 AND 100),
				asker_message_id INTEGER NOT NULL,
				question TEXT NOT NULL CHECK (length(question) BETWEEN 1 AND 500),
				status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','answered','dismissed')),
				notice_chat_id INTEGER, notice_message_id INTEGER,
				answer TEXT CHECK (answer IS NULL OR length(answer) BETWEEN 1 AND 2000),
				created_at TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
				answered_at TEXT CHECK (answered_at IS NULL OR answered_at GLOB ` + instantFormat + `),
				CHECK ((notice_chat_id IS NULL) = (notice_message_id IS NULL)),
				CHECK ((status='pending') = (answered_at IS NULL)),
				CHECK (answer IS NULL OR status='answered')
			)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_cq_notice ON coworker_questions (notice_chat_id, notice_message_id) WHERE notice_message_id IS NOT NULL`,
			`CREATE INDEX IF NOT EXISTS idx_cq_pending ON coworker_questions (chat_id) WHERE status='pending'`,
			`CREATE INDEX IF NOT EXISTS idx_cq_created ON coworker_questions (created_at)`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create coworker questions: %w", err)
			}
		}
		return nil
	})
}
