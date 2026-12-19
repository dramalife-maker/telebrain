package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1798300000 of the owner messages of the main conversation and the coordinator's handovers to the studios
type Migrate1798300000 struct {
}

// GetDescription of Migrate
func (*Migrate1798300000) GetDescription() string {
	return "新增 home_messages；studio_messages 加協調者轉交與主場原話，studio_tasks 與 studio_pm_queue 加來源，studio_events 加 handover：協調者派工給工作室"
}

// homeMessagesTable keeps the owner's own messages of the main conversation; a platform message is stored once.
// attachments_json names the files a message carried, without the files.
const homeMessagesTable = `
CREATE TABLE IF NOT EXISTS home_messages (
  id                  INTEGER PRIMARY KEY AUTOINCREMENT,
  chat_id             TEXT NOT NULL CHECK (chat_id <> ''),
  thread_id           TEXT CHECK (thread_id IS NULL OR thread_id <> ''),
  platform_message_id TEXT NOT NULL CHECK (platform_message_id <> ''),
  body                TEXT NOT NULL CHECK (length(body) <= 4096),
  attachments_json    TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(attachments_json) AND json_type(attachments_json) = 'array' AND json_array_length(attachments_json) <= 10),
  sent_at             TEXT NOT NULL CHECK (sent_at GLOB ` + instantFormat + `),
  created_at          TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
  CHECK (length(body) > 0 OR json_array_length(attachments_json) > 0),
  UNIQUE (chat_id, platform_message_id)
);
CREATE INDEX IF NOT EXISTS idx_home_messages_sent_at ON home_messages (sent_at);
`

// studioMessagesTable is studio_messages with the coordinator's handovers and the owner messages copied from the main
// conversation. home_message_id has no foreign key: the main-conversation message may be pruned before its copy.
// said_at is when the owner said the message (the time of the main-conversation message for a copy). quoted_json are
// the copied owner messages a handover passed on.
const studioMessagesTable = `CREATE TABLE studio_messages (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id       INTEGER NOT NULL REFERENCES studios(id) ON DELETE RESTRICT,
  role            TEXT NOT NULL CHECK (role IN ('owner','pm','system','coordinator')),
  body            TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 4096),
  task_ids_json   TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(task_ids_json) AND json_type(task_ids_json) = 'array' AND json_array_length(task_ids_json) <= 5),
  home_message_id INTEGER CHECK (home_message_id IS NULL OR home_message_id > 0),
  quoted_json     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(quoted_json) AND json_type(quoted_json) = 'array' AND json_array_length(quoted_json) <= 3),
  said_at         TEXT NOT NULL CHECK (said_at GLOB ` + instantFormat + `),
  created_at      TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
  CHECK (home_message_id IS NULL OR role = 'owner'),
  CHECK (quoted_json = '[]' OR role = 'coordinator'),
  UNIQUE (studio_id, home_message_id)
)`

// studioMessageIndexes are the indexes of the rebuilt studio_messages.
var studioMessageIndexes = []string{
	`CREATE INDEX IF NOT EXISTS idx_studio_messages_studio ON studio_messages (studio_id, id)`,
	`CREATE INDEX IF NOT EXISTS idx_studio_messages_created_at ON studio_messages (created_at)`,
}

// handoverEventsTable is studio_events with the handover kind and detail_json, the content of a handover or of a
// question the coordinator is told of. The coordinator may be told of a report, a failure, an interruption, a handover
// and a question.
const handoverEventsTable = `CREATE TABLE studio_events (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id      INTEGER NOT NULL REFERENCES studios(id) ON DELETE RESTRICT,
  session_id     INTEGER,
  task_id        INTEGER,
  kind           TEXT NOT NULL CHECK (kind IN ('assigned','started','progress','blocked','done','failed','interrupted','stopped','report',
                                               'queued','steps','asked','answered','renamed','renewed','handover')),
  summary        TEXT NOT NULL CHECK (length(summary) BETWEEN 1 AND 200),
  report_json    TEXT CHECK (report_json IS NULL OR (json_valid(report_json) AND length(report_json) <= 4000)),
  detail_json    TEXT CHECK (detail_json IS NULL OR (json_valid(detail_json) AND length(detail_json) <= 4000)),
  needs_decision INTEGER NOT NULL DEFAULT 0 CHECK (needs_decision IN (0,1)),
  read_at        TEXT CHECK (read_at IS NULL OR read_at GLOB ` + instantFormat + `),
  notify         INTEGER NOT NULL DEFAULT 0 CHECK (notify IN (0,1)),
  delivered_at   TEXT CHECK (delivered_at IS NULL OR delivered_at GLOB ` + instantFormat + `),
  created_at     TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
  CHECK (session_id IS NOT NULL OR task_id IS NOT NULL),
  CHECK ((kind = 'report') = (report_json IS NOT NULL)),
  CHECK (detail_json IS NULL OR kind IN ('handover','asked')),
  CHECK (kind <> 'handover' OR detail_json IS NOT NULL),
  CHECK (needs_decision = 0 OR kind = 'report'),
  CHECK (read_at IS NULL OR kind = 'report'),
  CHECK (notify = 0 OR kind IN ('report','failed','interrupted','handover','asked')),
  CHECK (delivered_at IS NULL OR notify = 1),
  FOREIGN KEY (session_id, studio_id) REFERENCES studio_sessions (id, studio_id) ON DELETE CASCADE,
  FOREIGN KEY (task_id, studio_id) REFERENCES studio_tasks (id, studio_id) ON DELETE CASCADE
)`

// Up creates home_messages, rebuilds studio_messages and studio_events when they have not got their new columns yet,
// and adds the sources of tasks and PM prompts. source_message_id has no foreign key: a task or prompt keeps its
// number after old messages are pruned.
func (*Migrate1798300000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(homeMessagesTable).Error; err != nil {
			return fmt.Errorf("create home_messages: %w", err)
		}
		if copied, err := hasColumn(tx, "studio_messages", "said_at"); err != nil {
			return err
		} else if !copied {
			if err := rebuildTable(tx, tableRebuild{
				table: "studio_messages", create: studioMessagesTable, after: studioMessageIndexes,
				columns: []string{"id", "studio_id", "role", "body", "task_ids_json", "said_at", "created_at"},
				selects: []string{"id", "studio_id", "role", "body", "task_ids_json", "created_at", "created_at"},
			}); err != nil {
				return err
			}
		}
		if detailed, err := hasColumn(tx, "studio_events", "detail_json"); err != nil {
			return err
		} else if !detailed {
			columns := []string{"id", "studio_id", "session_id", "task_id", "kind", "summary", "report_json", "needs_decision", "read_at", "notify", "delivered_at", "created_at"}
			if err := rebuildTable(tx, tableRebuild{
				table: "studio_events", create: handoverEventsTable, after: studioEventIndexes, columns: columns, selects: columns,
			}); err != nil {
				return err
			}
		}
		return ensureColumns(tx, []columnDefinition{
			{table: "studio_tasks", column: "source_message_id", definition: "INTEGER CHECK (source_message_id IS NULL OR source_message_id > 0)"},
			{table: "studio_pm_queue", column: "source_message_id", definition: "INTEGER CHECK (source_message_id IS NULL OR source_message_id > 0)"},
			{table: "studio_pm_queue", column: "handover", definition: "INTEGER NOT NULL DEFAULT 0 CHECK (handover IN (0,1))"},
		})
	})
}
