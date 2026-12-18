package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1798200000 of the standing PM and the tasks of a studio
type Migrate1798200000 struct {
}

// GetDescription of Migrate
func (*Migrate1798200000) GetDescription() string {
	return "新增 studio_tasks、studio_messages、studio_logs，studio_sessions 加 task_id，重建 studio_events：工作室改成常駐 PM 與任務"
}

// studioTaskTables are the tasks of the studios, the conversation of each studio with its PM and the output of the
// workers. A task holds a question exactly while it waits for the owner, and has ended exactly when ended_at is set;
// started_at is set once it leaves the queue. result_event_id has no foreign key: the event goes with the task.
const studioTaskTables = `
CREATE TABLE IF NOT EXISTS studio_tasks (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id       INTEGER NOT NULL REFERENCES studios(id) ON DELETE RESTRICT,
  title           TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 60 AND title = trim(title)),
  task_text       TEXT NOT NULL CHECK (length(task_text) BETWEEN 1 AND 2000),
  model           TEXT NOT NULL DEFAULT '',
  effort          TEXT NOT NULL DEFAULT '',
  status          TEXT NOT NULL CHECK (status IN ('queued','running','needs_you','done','failed','stopped')),
  steps_json      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(steps_json) AND json_type(steps_json) = 'array' AND json_array_length(steps_json) <= 20),
  question        TEXT NOT NULL DEFAULT '' CHECK (length(question) <= 120),
  options_json    TEXT CHECK (options_json IS NULL OR (json_valid(options_json) AND json_type(options_json) = 'array' AND json_array_length(options_json) BETWEEN 2 AND 4)),
  asked_at        TEXT CHECK (asked_at IS NULL OR asked_at GLOB ` + instantFormat + `),
  answer          INTEGER CHECK (answer IS NULL OR answer BETWEEN 0 AND 3),
  waited_seconds  INTEGER NOT NULL DEFAULT 0 CHECK (waited_seconds >= 0),
  result_event_id INTEGER,
  created_at      TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
  started_at      TEXT CHECK (started_at IS NULL OR started_at GLOB ` + instantFormat + `),
  ended_at        TEXT CHECK (ended_at IS NULL OR ended_at GLOB ` + instantFormat + `),
  CHECK ((status IN ('done','failed','stopped')) = (ended_at IS NOT NULL)),
  CHECK ((status = 'queued') = (started_at IS NULL)),
  CHECK ((status = 'needs_you') = (question <> '')),
  CHECK ((question <> '') = (options_json IS NOT NULL)),
  CHECK ((question <> '') = (asked_at IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS idx_studio_tasks_status ON studio_tasks (studio_id, status);
CREATE INDEX IF NOT EXISTS idx_studio_tasks_queued ON studio_tasks (studio_id, created_at, id) WHERE status = 'queued';
CREATE INDEX IF NOT EXISTS idx_studio_tasks_ended_at ON studio_tasks (ended_at) WHERE ended_at IS NOT NULL;
CREATE TABLE IF NOT EXISTS studio_messages (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id     INTEGER NOT NULL REFERENCES studios(id) ON DELETE RESTRICT,
  role          TEXT NOT NULL CHECK (role IN ('owner','pm','system')),
  body          TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
  task_ids_json TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(task_ids_json) AND json_type(task_ids_json) = 'array' AND json_array_length(task_ids_json) <= 5),
  created_at    TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `)
);
CREATE INDEX IF NOT EXISTS idx_studio_messages_studio ON studio_messages (studio_id, id);
CREATE INDEX IF NOT EXISTS idx_studio_messages_created_at ON studio_messages (created_at);
CREATE TABLE IF NOT EXISTS studio_logs (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id INTEGER NOT NULL REFERENCES studio_sessions(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL CHECK (kind IN ('text','tool','owner')),
  body       TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
  created_at TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `)
);
CREATE INDEX IF NOT EXISTS idx_studio_logs_session ON studio_logs (session_id, id);
CREATE INDEX IF NOT EXISTS idx_studio_logs_created_at ON studio_logs (created_at);
`

// studioEventsTable is studio_events with the kinds of tasks and a task_id. An event has a session, a task or both;
// with no session the composite foreign key is not checked.
const studioEventsTable = `CREATE TABLE studio_events (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id      INTEGER NOT NULL REFERENCES studios(id) ON DELETE RESTRICT,
  session_id     INTEGER,
  task_id        INTEGER REFERENCES studio_tasks(id) ON DELETE CASCADE,
  kind           TEXT NOT NULL CHECK (kind IN ('assigned','started','progress','blocked','done','failed','interrupted','stopped','report',
                                               'queued','steps','asked','answered','renamed','renewed')),
  summary        TEXT NOT NULL CHECK (length(summary) BETWEEN 1 AND 200),
  report_json    TEXT CHECK (report_json IS NULL OR (json_valid(report_json) AND length(report_json) <= 4000)),
  needs_decision INTEGER NOT NULL DEFAULT 0 CHECK (needs_decision IN (0,1)),
  read_at        TEXT CHECK (read_at IS NULL OR read_at GLOB ` + instantFormat + `),
  notify         INTEGER NOT NULL DEFAULT 0 CHECK (notify IN (0,1)),
  delivered_at   TEXT CHECK (delivered_at IS NULL OR delivered_at GLOB ` + instantFormat + `),
  created_at     TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
  CHECK (session_id IS NOT NULL OR task_id IS NOT NULL),
  CHECK ((kind = 'report') = (report_json IS NOT NULL)),
  CHECK (needs_decision = 0 OR kind = 'report'),
  CHECK (read_at IS NULL OR kind = 'report'),
  CHECK (notify = 0 OR kind IN ('report','failed','interrupted')),
  CHECK (delivered_at IS NULL OR notify = 1),
  FOREIGN KEY (session_id, studio_id) REFERENCES studio_sessions (id, studio_id) ON DELETE CASCADE
)`

// studioEventIndexes are the indexes of the rebuilt studio_events.
var studioEventIndexes = []string{
	`CREATE INDEX IF NOT EXISTS idx_studio_events_session ON studio_events (session_id, id)`,
	`CREATE INDEX IF NOT EXISTS idx_studio_events_task ON studio_events (task_id, id) WHERE task_id IS NOT NULL`,
	`CREATE INDEX IF NOT EXISTS idx_studio_events_created_at ON studio_events (created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_studio_events_reports ON studio_events (studio_id, id DESC) WHERE kind = 'report'`,
	`CREATE INDEX IF NOT EXISTS idx_studio_events_unread_decisions ON studio_events (studio_id) WHERE kind = 'report' AND needs_decision = 1 AND read_at IS NULL`,
	`CREATE INDEX IF NOT EXISTS idx_studio_events_undelivered ON studio_events (id) WHERE notify = 1 AND delivered_at IS NULL`,
}

// Up creates the task tables, adds task_id to studio_sessions and rebuilds studio_events with task_id when it lacks
// it; the events of the first version keep their ids and have no task.
func (*Migrate1798200000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(studioTaskTables).Error; err != nil {
			return fmt.Errorf("create the studio task tables: %w", err)
		}
		if err := ensureColumns(tx, []columnDefinition{
			{table: "studio_sessions", column: "task_id", definition: "INTEGER REFERENCES studio_tasks(id) ON DELETE CASCADE"},
		}); err != nil {
			return err
		}
		if err := tx.Exec(`CREATE INDEX IF NOT EXISTS idx_studio_sessions_task ON studio_sessions (task_id) WHERE task_id IS NOT NULL`).Error; err != nil {
			return fmt.Errorf("index the task of studio sessions: %w", err)
		}
		rebuilt, err := hasColumn(tx, "studio_events", "task_id")
		if err != nil || rebuilt {
			return err
		}
		return rebuildTable(tx, tableRebuild{
			table:  "studio_events",
			create: studioEventsTable,
			columns: []string{"id", "studio_id", "session_id", "task_id", "kind", "summary", "report_json", "needs_decision", "read_at", "notify",
				"delivered_at", "created_at"},
			selects: []string{"id", "studio_id", "session_id", "NULL", "kind", "summary", "report_json", "needs_decision", "read_at", "notify",
				"delivered_at", "created_at"},
			after: studioEventIndexes,
		})
	})
}
