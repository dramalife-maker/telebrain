package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796306460 of the agent id and home and the accessible projects of every agent
type Migrate1796306460 struct {
}

// GetDescription of Migrate
func (*Migrate1796306460) GetDescription() string {
	return "agents 加不變的編號與家，新增每個 agent 可存取的專案清單 agent_projects"
}

// agentsWithHomeTable is the agents table of this version; home_dir is blank or an absolute path.
const agentsWithHomeTable = `CREATE TABLE agents (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	name        TEXT    NOT NULL UNIQUE,
	provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
	model       TEXT,
	effort      TEXT,
	good_at     TEXT    NOT NULL DEFAULT '',
	enabled     INTEGER NOT NULL DEFAULT 1,
	home_dir    TEXT    NOT NULL DEFAULT '' CHECK (home_dir = '' OR home_dir GLOB '/*' OR home_dir GLOB '[A-Za-z]:[/\]*')
)`

var agentProjectStatements = []string{
	`CREATE TABLE IF NOT EXISTS agent_projects (
		agent_id   INTEGER NOT NULL REFERENCES agents(id)   ON DELETE CASCADE,
		project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		PRIMARY KEY (agent_id, project_id)
	) WITHOUT ROWID`,
	`CREATE INDEX IF NOT EXISTS idx_agent_projects_project ON agent_projects (project_id)`,
	// the projects the sessions of an agent are bound to
	`INSERT OR IGNORE INTO agent_projects (agent_id, project_id)
		SELECT a.id, s.project_id FROM sessions s
		JOIN agents a ON a.name = s.agent JOIN projects p ON p.id = s.project_id
		WHERE s.project_id IS NOT NULL AND s.agent IS NOT NULL`,
	// a session without an agent runs on the brain agent; a setting without a row reads as claude-code
	`INSERT OR IGNORE INTO agent_projects (agent_id, project_id)
		SELECT a.id, s.project_id FROM sessions s
		JOIN agents a ON a.name = COALESCE((SELECT json_extract(value, '$') FROM app_settings WHERE key = 'brain.agent'), 'claude-code')
		JOIN projects p ON p.id = s.project_id
		WHERE s.project_id IS NOT NULL AND s.agent IS NULL`,
}

// Up gives every agent its rowid as an id that is never reused and a blank home, and fills agent_projects from the
// projects the sessions are bound to. Nothing changes once agents has the id. sessions references agents(name), so it
// gives up that key while agents is rebuilt and is rebuilt again to take it back.
func (*Migrate1796306460) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		migrated, err := hasColumn(tx, "agents", "id")
		if err != nil || migrated {
			return err
		}
		sessions := func(agentConstraint string) tableRebuild {
			return tableRebuild{
				table: "sessions", create: fmt.Sprintf(createProvidersSessionsTable, agentConstraint),
				columns: sessionColumns, selects: sessionColumns,
				after: []string{`CREATE UNIQUE INDEX idx_sessions_conversation ON sessions (chat_id, ifnull(thread_id, 0))`},
			}
		}
		copied := []string{"name", "provider_id", "model", "effort", "good_at", "enabled"}
		agents := tableRebuild{
			table: "agents", create: agentsWithHomeTable,
			columns: append([]string{"id"}, copied...), selects: append([]string{"rowid"}, copied...),
			after: []string{createAgentsProviderIndex},
		}
		for _, plan := range []tableRebuild{sessions(""), agents} {
			if err := rebuildTable(tx, plan); err != nil {
				return err
			}
		}
		for _, statement := range agentProjectStatements {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("fill agent_projects: %w", err)
			}
		}
		return rebuildTable(tx, sessions(sessionsAgentKey))
	})
}
