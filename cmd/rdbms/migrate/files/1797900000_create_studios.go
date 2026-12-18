package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1797900000 of the tables of the studios
type Migrate1797900000 struct {
}

// GetDescription of Migrate
func (*Migrate1797900000) GetDescription() string {
	return "新增 studios、studio_sessions、studio_events：工作室、它的窗口與 worker session、事件與回報"
}

// studioTables are the studio tables. Times are Taiwan time with +08:00. A session runs while ended_at is NULL; a window
// has no parent and a worker has one of its own studio; a studio has at most one running window. An event belongs to
// the studio of its session. report_json, needs_decision and read_at
// belong to events of kind report; notify marks the events the coordinator is told of and delivered_at is when it was.
const studioTables = `
CREATE TABLE IF NOT EXISTS studios (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  name          TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (length(name) BETWEEN 1 AND 40 AND name = trim(name)),
  purpose       TEXT NOT NULL DEFAULT '' CHECK (length(purpose) <= 200),
  window_model  TEXT NOT NULL DEFAULT '',
  window_effort TEXT NOT NULL DEFAULT '',
  status        TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','paused')),
  created_at    TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
  updated_at    TEXT NOT NULL CHECK (updated_at GLOB ` + instantFormat + `)
);
CREATE TABLE IF NOT EXISTS studio_sessions (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id      INTEGER NOT NULL REFERENCES studios(id) ON DELETE RESTRICT,
  role           TEXT NOT NULL CHECK (role IN ('window','worker')),
  parent_id      INTEGER,
  task           TEXT NOT NULL CHECK (length(task) BETWEEN 1 AND 100),
  task_text      TEXT NOT NULL CHECK (length(task_text) BETWEEN 1 AND 2000),
  model          TEXT NOT NULL DEFAULT '',
  effort         TEXT NOT NULL DEFAULT '',
  acp_session_id TEXT CHECK (acp_session_id IS NULL OR acp_session_id <> ''),
  status         TEXT NOT NULL CHECK (status IN ('idle','running','blocked','done','failed','stopped')),
  started_at     TEXT NOT NULL CHECK (started_at GLOB ` + instantFormat + `),
  ended_at       TEXT CHECK (ended_at IS NULL OR ended_at GLOB ` + instantFormat + `),
  last_event_at  TEXT NOT NULL CHECK (last_event_at GLOB ` + instantFormat + `),
  CHECK ((role = 'window') = (parent_id IS NULL)),
  CHECK ((status IN ('done','failed','stopped')) = (ended_at IS NOT NULL)),
  UNIQUE (id, studio_id),
  FOREIGN KEY (parent_id, studio_id) REFERENCES studio_sessions (id, studio_id) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_studio_sessions_one_window ON studio_sessions (studio_id) WHERE role = 'window' AND ended_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_studio_sessions_running ON studio_sessions (studio_id, role) WHERE ended_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_studio_sessions_parent ON studio_sessions (parent_id) WHERE parent_id IS NOT NULL;
CREATE TABLE IF NOT EXISTS studio_events (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id      INTEGER NOT NULL REFERENCES studios(id) ON DELETE RESTRICT,
  session_id     INTEGER NOT NULL,
  kind           TEXT NOT NULL CHECK (kind IN ('assigned','started','progress','blocked','done','failed','interrupted','stopped','report')),
  summary        TEXT NOT NULL CHECK (length(summary) BETWEEN 1 AND 200),
  report_json    TEXT CHECK (report_json IS NULL OR (json_valid(report_json) AND length(report_json) <= 4000)),
  needs_decision INTEGER NOT NULL DEFAULT 0 CHECK (needs_decision IN (0,1)),
  read_at        TEXT CHECK (read_at IS NULL OR read_at GLOB ` + instantFormat + `),
  notify         INTEGER NOT NULL DEFAULT 0 CHECK (notify IN (0,1)),
  delivered_at   TEXT CHECK (delivered_at IS NULL OR delivered_at GLOB ` + instantFormat + `),
  created_at     TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
  CHECK ((kind = 'report') = (report_json IS NOT NULL)),
  CHECK (needs_decision = 0 OR kind = 'report'),
  CHECK (read_at IS NULL OR kind = 'report'),
  CHECK (notify = 0 OR kind IN ('report','failed','interrupted')),
  CHECK (delivered_at IS NULL OR notify = 1),
  FOREIGN KEY (session_id, studio_id) REFERENCES studio_sessions (id, studio_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_studio_events_session ON studio_events (session_id, id);
CREATE INDEX IF NOT EXISTS idx_studio_events_created_at ON studio_events (created_at);
CREATE INDEX IF NOT EXISTS idx_studio_events_reports ON studio_events (studio_id, id DESC) WHERE kind = 'report';
CREATE INDEX IF NOT EXISTS idx_studio_events_unread_decisions ON studio_events (studio_id) WHERE kind = 'report' AND needs_decision = 1 AND read_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_studio_events_undelivered ON studio_events (id) WHERE notify = 1 AND delivered_at IS NULL;
`

// Up creates the tables and indexes that are not there yet.
func (*Migrate1797900000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(studioTables).Error; err != nil {
			return fmt.Errorf("create the studio tables: %w", err)
		}
		return nil
	})
}
