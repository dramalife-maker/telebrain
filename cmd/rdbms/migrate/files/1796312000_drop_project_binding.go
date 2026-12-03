package files

import "gorm.io/gorm"

// Migrate1796312000 of the removal of the project a session is bound to and of the system prompt of a project
type Migrate1796312000 struct {
}

// GetDescription of Migrate
func (*Migrate1796312000) GetDescription() string {
	return "拿掉話題綁專案：sessions 移除 project_id，projects 移除 system_prompt"
}

// unboundSessionsTable is the sessions table of this version.
const unboundSessionsTable = `CREATE TABLE sessions (
	id               INTEGER PRIMARY KEY,
	chat_id          INTEGER NOT NULL,
	thread_id        INTEGER,
	agent_session_id TEXT    NOT NULL,
	agent            TEXT    ` + sessionsAgentKey + `,
	system_prompt    TEXT,
	summary          TEXT,
	updated_at       TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%d %H:%M:%S', 'now', '+8 hours') || '+08:00')
)`

var unboundSessionColumns = []string{"id", "chat_id", "thread_id", "agent_session_id", "agent", "system_prompt", "summary", "updated_at"}

// Up rebuilds sessions without project_id and drops projects.system_prompt; each step is skipped once its column is
// gone.
func (*Migrate1796312000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		isBound, err := hasColumn(tx, "sessions", "project_id")
		if err != nil {
			return err
		}
		if isBound {
			if err := rebuildTable(tx, tableRebuild{
				table: "sessions", create: unboundSessionsTable,
				columns: unboundSessionColumns, selects: unboundSessionColumns,
				after: []string{`CREATE UNIQUE INDEX idx_sessions_conversation ON sessions (chat_id, ifnull(thread_id, 0))`},
			}); err != nil {
				return err
			}
		}
		return dropColumnIfExists(tx, "projects", "system_prompt")
	})
}
