package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1798800000 of the topics telebrain makes in the owner's private chat
type Migrate1798800000 struct {
}

// GetDescription of Migrate
func (*Migrate1798800000) GetDescription() string {
	return "新增 home_topics：主場私聊的五個主題，用過的舊主題，以及最近一次建不起來的時間"
}

// homeTopicsTable keeps every topic telebrain made in a home chat. An active row is the topic its kind is sent to, a
// retired one a topic that could not be written any more, and a refused one, without a topic, is when making a topic of
// the kind last failed. A kind has at most one active and one refused row per chat; retired rows are kept.
const homeTopicsTable = `
CREATE TABLE IF NOT EXISTS home_topics (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  chat_id    INTEGER NOT NULL CHECK (chat_id <> 0),
  kind       TEXT NOT NULL CHECK (kind IN ('coordinator','summaries','studio','todos','inbox')),
  thread_id  INTEGER CHECK (thread_id IS NULL OR thread_id > 0),
  status     TEXT NOT NULL CHECK (status IN ('active','retired','refused')),
  created_at TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
  CHECK ((status = 'refused') = (thread_id IS NULL)),
  UNIQUE (chat_id, thread_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_home_topics_current ON home_topics (chat_id, kind, status) WHERE status <> 'retired';
`

// Up creates home_topics unless it exists.
func (*Migrate1798800000) Up(db *gorm.DB) error {
	if err := db.Exec(homeTopicsTable).Error; err != nil {
		return fmt.Errorf("create home_topics: %w", err)
	}
	return nil
}
