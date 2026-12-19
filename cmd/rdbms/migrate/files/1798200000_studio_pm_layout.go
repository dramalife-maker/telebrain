package files

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Migrate1798200000 of the standing PM and the tasks of a studio
type Migrate1798200000 struct {
}

// GetDescription of Migrate
func (*Migrate1798200000) GetDescription() string {
	return "新增 studio_tasks、studio_messages、studio_logs、studio_pm_queue，studio_sessions 加 task_id，重建 studio_events：工作室改成常駐 PM 與任務"
}

// studioTaskTables are the tasks of the studios, the conversation of each studio with its PM and the prompts that wait
// for each PM. done_task and reminder_task have no foreign key: a prompt about a deleted task is still delivered. A task holds a question exactly while it waits for the owner, and has ended exactly when ended_at is set;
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
  CHECK ((question <> '') = (asked_at IS NOT NULL)),
  UNIQUE (id, studio_id)
);
CREATE INDEX IF NOT EXISTS idx_studio_tasks_status ON studio_tasks (studio_id, status);
CREATE INDEX IF NOT EXISTS idx_studio_tasks_queued ON studio_tasks (studio_id, created_at, id) WHERE status = 'queued';
CREATE INDEX IF NOT EXISTS idx_studio_tasks_ended_at ON studio_tasks (ended_at) WHERE ended_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_studio_tasks_open ON studio_tasks (id) WHERE status IN ('running','needs_you');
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
CREATE TABLE IF NOT EXISTS studio_pm_queue (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id     INTEGER NOT NULL REFERENCES studios(id) ON DELETE CASCADE,
  body          TEXT NOT NULL CHECK (length(body) >= 1),
  done_task     INTEGER CHECK (done_task IS NULL OR done_task > 0),
  reminder_task INTEGER CHECK (reminder_task IS NULL OR reminder_task > 0),
  created_at    TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `)
);
CREATE INDEX IF NOT EXISTS idx_studio_pm_queue_studio ON studio_pm_queue (studio_id, id);
`

// studioSessionsTable is studio_sessions with the task of a worker or sub-worker; the task belongs to the same studio.
const studioSessionsTable = `CREATE TABLE studio_sessions (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id      INTEGER NOT NULL REFERENCES studios(id) ON DELETE RESTRICT,
  role           TEXT NOT NULL CHECK (role IN ('window','worker')),
  parent_id      INTEGER,
  task_id        INTEGER,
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
  UNIQUE (id, task_id),
  FOREIGN KEY (parent_id, studio_id) REFERENCES studio_sessions (id, studio_id) ON DELETE RESTRICT,
  FOREIGN KEY (task_id, studio_id) REFERENCES studio_tasks (id, studio_id) ON DELETE CASCADE
)`

// studioSessionIndexes are the indexes of the rebuilt studio_sessions.
var studioSessionIndexes = []string{
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_studio_sessions_one_window ON studio_sessions (studio_id) WHERE role = 'window' AND ended_at IS NULL`,
	`CREATE INDEX IF NOT EXISTS idx_studio_sessions_running ON studio_sessions (studio_id, role) WHERE ended_at IS NULL`,
	`CREATE INDEX IF NOT EXISTS idx_studio_sessions_parent ON studio_sessions (parent_id) WHERE parent_id IS NOT NULL`,
	`CREATE INDEX IF NOT EXISTS idx_studio_sessions_task ON studio_sessions (task_id) WHERE task_id IS NOT NULL`,
}

// studioLogsTable is the output of the workers and sub-workers; a line belongs to the task of its session.
const studioLogsTable = `CREATE TABLE IF NOT EXISTS studio_logs (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id INTEGER NOT NULL,
  task_id    INTEGER NOT NULL,
  kind       TEXT NOT NULL CHECK (kind IN ('text','tool','owner')),
  body       TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
  created_at TEXT NOT NULL CHECK (created_at GLOB ` + instantFormat + `),
  FOREIGN KEY (session_id, task_id) REFERENCES studio_sessions (id, task_id) ON DELETE CASCADE
)`

// studioLogIndexes are the indexes of studio_logs.
var studioLogIndexes = []string{
	`CREATE INDEX IF NOT EXISTS idx_studio_logs_task ON studio_logs (task_id, id)`,
	`CREATE INDEX IF NOT EXISTS idx_studio_logs_session ON studio_logs (session_id)`,
	`CREATE INDEX IF NOT EXISTS idx_studio_logs_created_at ON studio_logs (created_at)`,
}

// studioEventsTable is studio_events with the kinds of tasks and a task_id. An event has a session, a task or both;
// with no session or no task the composite foreign key of the missing one is not checked.
const studioEventsTable = `CREATE TABLE studio_events (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  studio_id      INTEGER NOT NULL REFERENCES studios(id) ON DELETE RESTRICT,
  session_id     INTEGER,
  task_id        INTEGER,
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
  FOREIGN KEY (session_id, studio_id) REFERENCES studio_sessions (id, studio_id) ON DELETE CASCADE,
  FOREIGN KEY (task_id, studio_id) REFERENCES studio_tasks (id, studio_id) ON DELETE CASCADE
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

// Up creates the task tables, rebuilds studio_sessions with the task of a worker and studio_events with a task_id
// when studio_sessions has no foreign key to its task yet, and creates studio_logs; events and sessions of the first
// version keep their ids and have no task. studio_events and studio_logs reference studio_sessions, so they are held
// in tables of their own while it is rebuilt.
func (*Migrate1798200000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(studioTaskTables).Error; err != nil {
			return fmt.Errorf("create the studio task tables: %w", err)
		}
		keyed, err := sessionsHaveTaskKey(tx)
		if err != nil {
			return err
		}
		if !keyed {
			if err := rebuildStudioSessions(tx); err != nil {
				return err
			}
		}
		for _, statement := range append([]string{studioLogsTable}, studioLogIndexes...) {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create studio_logs: %w", err)
			}
		}
		return nil
	})
}

// sessionsHaveTaskKey tells whether studio_sessions has its composite foreign key to studio_tasks.
func sessionsHaveTaskKey(tx *gorm.DB) (bool, error) {
	var count int64
	if err := tx.Raw(`SELECT count(*) FROM pragma_foreign_key_list('studio_sessions') WHERE "table" = 'studio_tasks' AND "from" = 'task_id'`).Scan(&count).Error; err != nil {
		return false, fmt.Errorf("inspect the foreign keys of studio_sessions: %w", err)
	}
	return count > 0, nil
}

// heldTable is a table that references studio_sessions, copied out while studio_sessions is rebuilt.
type heldTable struct {
	table     string
	create    string
	columns   []string
	selects   []string
	indexes   []string
	exists    bool
	highWater int64
	hasSeq    bool
}

func (held *heldTable) hold(tx *gorm.DB) error {
	exists, err := tableExists(tx, held.table)
	if err != nil || !exists {
		return err
	}
	held.exists = true
	if held.highWater, held.hasSeq, err = sequenceOf(tx, held.table); err != nil {
		return err
	}
	for _, statement := range []string{
		fmt.Sprintf("CREATE TABLE %s_hold AS SELECT * FROM %s", held.table, held.table),
		fmt.Sprintf("DROP TABLE %s", held.table),
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return fmt.Errorf("hold %s: %w", held.table, err)
		}
	}
	return nil
}

func (held *heldTable) restore(tx *gorm.DB) error {
	if !held.exists {
		return nil
	}
	statements := []string{
		held.create,
		fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s_hold h", held.table, strings.Join(held.columns, ", "), strings.Join(held.selects, ", "), held.table),
		fmt.Sprintf("DROP TABLE %s_hold", held.table),
	}
	for _, statement := range append(statements, held.indexes...) {
		if err := tx.Exec(statement).Error; err != nil {
			return fmt.Errorf("restore %s: %w", held.table, err)
		}
	}
	if held.hasSeq {
		if err := keepSequence(tx, held.table, held.highWater); err != nil {
			return err
		}
	}
	return checkForeignKeys(tx, held.table)
}

// rebuildStudioSessions rebuilds studio_sessions with its task, and studio_events and studio_logs around it.
func rebuildStudioSessions(tx *gorm.DB) error {
	eventsHaveTask, err := hasColumn(tx, "studio_events", "task_id")
	if err != nil {
		return err
	}
	eventTask := "NULL"
	if eventsHaveTask {
		eventTask = "h.task_id"
	}
	eventColumns := []string{"id", "studio_id", "session_id", "task_id", "kind", "summary", "report_json", "needs_decision", "read_at", "notify", "delivered_at", "created_at"}
	eventSelects := []string{"h.id", "h.studio_id", "h.session_id", eventTask, "h.kind", "h.summary", "h.report_json", "h.needs_decision", "h.read_at", "h.notify", "h.delivered_at", "h.created_at"}
	events := &heldTable{table: "studio_events", create: studioEventsTable, columns: eventColumns, selects: eventSelects, indexes: studioEventIndexes}
	logs := &heldTable{
		table: "studio_logs", create: studioLogsTable, indexes: studioLogIndexes,
		columns: []string{"id", "session_id", "task_id", "kind", "body", "created_at"},
		selects: []string{"h.id", "h.session_id", "(SELECT s.task_id FROM studio_sessions s WHERE s.id = h.session_id)", "h.kind", "h.body", "h.created_at"},
	}
	for _, held := range []*heldTable{events, logs} {
		if err := held.hold(tx); err != nil {
			return err
		}
	}
	sessionsHaveTask, err := hasColumn(tx, "studio_sessions", "task_id")
	if err != nil {
		return err
	}
	sessionTask := "NULL"
	if sessionsHaveTask {
		sessionTask = "task_id"
	}
	if err := rebuildSessionsTable(tx, sessionTask); err != nil {
		return err
	}
	for _, held := range []*heldTable{events, logs} {
		if err := held.restore(tx); err != nil {
			return err
		}
	}
	return nil
}

// rebuildSessionsTable is rebuildTable for studio_sessions, whose rows reference each other: the old rows are deleted
// leaves first before the old table is dropped, because dropping it would delete a parent before its sub-workers.
func rebuildSessionsTable(tx *gorm.DB, sessionTask string) error {
	highWater, hasHighWater, err := sequenceOf(tx, "studio_sessions")
	if err != nil {
		return err
	}
	columns := "id, studio_id, role, parent_id, task_id, task, task_text, model, effort, acp_session_id, status, started_at, ended_at, last_event_at"
	selects := "id, studio_id, role, parent_id, " + sessionTask + ", task, task_text, model, effort, acp_session_id, status, started_at, ended_at, last_event_at"
	for _, statement := range []string{
		"ALTER TABLE studio_sessions RENAME TO studio_sessions_legacy",
		studioSessionsTable,
		"INSERT INTO studio_sessions (" + columns + ") SELECT " + selects + " FROM studio_sessions_legacy ORDER BY id",
	} {
		if err := tx.Exec(statement).Error; err != nil {
			return fmt.Errorf("rebuild studio_sessions: %w", err)
		}
	}
	for {
		deleted := tx.Exec(`DELETE FROM studio_sessions_legacy WHERE id NOT IN (SELECT parent_id FROM studio_sessions_legacy WHERE parent_id IS NOT NULL)`)
		if deleted.Error != nil {
			return fmt.Errorf("rebuild studio_sessions: empty the old table: %w", deleted.Error)
		}
		if deleted.RowsAffected == 0 {
			break
		}
	}
	for _, statement := range append([]string{"DROP TABLE studio_sessions_legacy"}, studioSessionIndexes...) {
		if err := tx.Exec(statement).Error; err != nil {
			return fmt.Errorf("rebuild studio_sessions: %w", err)
		}
	}
	if hasHighWater {
		if err := keepSequence(tx, "studio_sessions", highWater); err != nil {
			return err
		}
	}
	return checkForeignKeys(tx, "studio_sessions")
}
