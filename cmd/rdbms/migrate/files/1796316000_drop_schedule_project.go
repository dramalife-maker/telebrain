package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796316000 of the removal of the project of schedules and followups
type Migrate1796316000 struct {
}

// GetDescription of Migrate
func (*Migrate1796316000) GetDescription() string {
	return "排程與追蹤事項移除 project_id，原本指定的專案加進該 agent 的可存取清單"
}

// scheduleProjectAccess adds every (agent, project) named by a schedule or a followup to agent_projects; a row without
// an agent, or naming an agent or a project that does not exist, adds nothing.
const scheduleProjectAccess = `INSERT OR IGNORE INTO agent_projects (agent_id, project_id)
	SELECT a.id, x.project_id
	FROM (SELECT agent_type, project_id FROM schedules WHERE project_id IS NOT NULL AND agent_type IS NOT NULL
	      UNION SELECT agent_type, project_id FROM followups WHERE project_id IS NOT NULL) x
	JOIN agents a ON a.name = x.agent_type
	JOIN projects p ON p.id = x.project_id`

// unprojectedSchedulesTable is the schedules table of this version.
var unprojectedSchedulesTable = `CREATE TABLE schedules (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	title             TEXT    NOT NULL,
	kind              TEXT    NOT NULL CHECK (kind IN ('static', 'agent')),
	prompt            TEXT    NOT NULL,
	cron              TEXT    NOT NULL,
	is_recurring      INTEGER NOT NULL CHECK (is_recurring IN (0, 1)),
	next_run          TEXT    ` + instantCheck("next_run") + `,
	status            TEXT    NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'done')),
	chat_id           INTEGER NOT NULL,
	message_thread_id INTEGER,
	sphere            TEXT    NOT NULL CHECK (sphere IN ('personal', 'work')),
	agent_type        TEXT,
	agent_model       TEXT,
	paused_at         TEXT    ` + instantCheck("paused_at") + `,
	last_run_at       TEXT    ` + instantCheck("last_run_at") + `,
	last_result       TEXT    CHECK (last_result IS NULL OR last_result IN ('ok', 'failed', 'skipped')),
	last_error        TEXT,
	created_at        TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (created_at GLOB ` + instantFormat + `)
)`

// unprojectedFollowupsTable is the followups table of this version.
var unprojectedFollowupsTable = `CREATE TABLE followups (
	id                INTEGER PRIMARY KEY AUTOINCREMENT,
	title             TEXT    NOT NULL,
	prompt            TEXT    NOT NULL,
	chat_id           INTEGER NOT NULL,
	message_thread_id INTEGER,
	agent_type        TEXT    NOT NULL,
	agent_model       TEXT,
	next_run          TEXT    NOT NULL CHECK (next_run GLOB ` + instantFormat + `),
	interval_seconds  INTEGER NOT NULL DEFAULT 300,
	attempt_count     INTEGER NOT NULL DEFAULT 0,
	status            TEXT    NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'done', 'abandoned')),
	result_summary    TEXT,
	brain_notified    INTEGER NOT NULL DEFAULT 0 CHECK (brain_notified IN (0, 1)),
	created_at        TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (created_at GLOB ` + instantFormat + `)
)`

// Up fills agent_projects from the projects of schedules and followups, then rebuilds both tables without project_id.
// Nothing changes once schedules has no project_id. A column the new tables do not define fails the migration.
func (*Migrate1796316000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		hasProject, err := hasColumn(tx, "schedules", "project_id")
		if err != nil || !hasProject {
			return err
		}
		if err := tx.Exec(scheduleProjectAccess).Error; err != nil {
			return fmt.Errorf("fill agent_projects: %w", err)
		}
		plans := []tableRebuild{
			{
				table: "schedules", create: unprojectedSchedulesTable,
				after: []string{`CREATE INDEX idx_schedules_due ON schedules (next_run, id) WHERE status = 'active' AND paused_at IS NULL AND next_run IS NOT NULL`},
			},
			{
				table: "followups", create: unprojectedFollowupsTable,
				after: []string{
					`CREATE INDEX idx_followups_due ON followups (next_run) WHERE status = 'active'`,
					`CREATE INDEX idx_followups_pending_notify ON followups (id) WHERE status = 'done' AND brain_notified = 0`,
				},
			},
		}
		for _, plan := range plans {
			var columns []string
			if err := tx.Raw("SELECT name FROM pragma_table_info(?) WHERE name != 'project_id' ORDER BY cid", plan.table).Scan(&columns).Error; err != nil {
				return fmt.Errorf("list the columns of %s: %w", plan.table, err)
			}
			plan.columns, plan.selects = columns, columns
			if err := rebuildTable(tx, plan); err != nil {
				return err
			}
		}
		return nil
	})
}
