package files

import (
	"encoding/json"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Migrate1795850875 of the AI providers: how a tool is launched moves from the agents into the providers table
type Migrate1795850875 struct {
}

// GetDescription of Migrate
func (*Migrate1795850875) GetDescription() string {
	return "AI Provider 獨立成 providers 表，agents 改以 provider_id 引用"
}

const createProvidersTable = `CREATE TABLE IF NOT EXISTS providers (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	kind      TEXT    NOT NULL CHECK (kind IN ('claude-code', 'cursor', 'agy', 'kiro', 'codex')),
	name      TEXT    NOT NULL UNIQUE CHECK (length(trim(name)) > 0),
	command   TEXT    NOT NULL DEFAULT '',
	args_json TEXT    CHECK (args_json IS NULL OR (json_valid(args_json) AND json_type(args_json) = 'array')),
	env_json  TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(env_json) AND json_type(env_json) = 'object')
)`

const seedDefaultProviders = `INSERT OR IGNORE INTO providers (id, kind, name) VALUES
	(1, 'claude-code', 'Claude Code'), (2, 'cursor', 'Cursor'), (3, 'agy', 'Antigravity'), (4, 'kiro', 'Kiro'), (5, 'codex', 'Codex')`

const createProvidersAgentsTable = `CREATE TABLE agents (
	name        TEXT    PRIMARY KEY,
	provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
	model       TEXT,
	effort      TEXT,
	good_at     TEXT    NOT NULL DEFAULT '',
	enabled     INTEGER NOT NULL DEFAULT 1
)`

const createAgentsProviderIndex = `CREATE INDEX IF NOT EXISTS idx_agents_provider_id ON agents (provider_id)`

// createProvidersSessionsTable is the sessions table of this version; %s is the constraint of the agent column.
const createProvidersSessionsTable = `CREATE TABLE sessions (
	id               INTEGER PRIMARY KEY,
	chat_id          INTEGER NOT NULL,
	thread_id        INTEGER,
	agent_session_id TEXT    NOT NULL,
	agent            TEXT    %s,
	project_id       INTEGER REFERENCES projects(id) ON DELETE SET NULL,
	system_prompt    TEXT,
	summary          TEXT,
	updated_at       TEXT    NOT NULL DEFAULT (strftime('%%Y-%%m-%%d %%H:%%M:%%S', 'now', '+8 hours') || '+08:00')
)`

const sessionsAgentKey = `REFERENCES agents(name) ON UPDATE CASCADE ON DELETE SET NULL`

var sessionColumns = []string{"id", "chat_id", "thread_id", "agent_session_id", "agent", "project_id", "system_prompt", "summary", "updated_at"}

// providerKind is a kind with its display name and the launch defaults an agent of the former shape ran with.
type providerKind struct {
	name    string
	command string
	args    []string
}

// formerKinds are the defaults at the time of this migration; they do not follow later changes of the program.
var formerKinds = map[string]providerKind{
	"claude-code": {name: "Claude Code", command: "claude-agent-acp", args: []string{"--allowedTools", "mcp__*"}},
	"cursor":      {name: "Cursor", command: "agent", args: []string{"acp"}},
	"agy":         {name: "Antigravity", command: "agy", args: []string{"acp"}},
	"kiro":        {name: "Kiro", command: "kiro-cli", args: []string{"acp"}},
	"codex":       {name: "Codex", command: "codex", args: []string{}},
}

// formerAgent is an agents row that still holds its launch settings.
type formerAgent struct {
	Name     string
	Profile  string
	Command  string
	ArgsJSON *string `gorm:"column:args_json"`
}

// launch is the command line a former agent started: the trimmed command and the args, each replaced by the default of
// its kind when blank or NULL; the args are encoded in one canonical form.
func (agent formerAgent) launch(kind providerKind) (string, string, error) {
	command := strings.TrimSpace(agent.Command)
	if command == "" {
		command = kind.command
	}
	var args []string
	if agent.ArgsJSON != nil && *agent.ArgsJSON != "" {
		// the decoder error would quote the args, which may hold a secret
		if err := json.Unmarshal([]byte(*agent.ArgsJSON), &args); err != nil {
			return "", "", fmt.Errorf("agent %q: args_json is not a list of texts; fix the row before migrating", agent.Name)
		}
	}
	if args == nil {
		args = kind.args
	}
	encoded, err := encodeArgs(args)
	return command, encoded, err
}

func encodeArgs(args []string) (string, error) {
	encoded, err := json.Marshal(append([]string{}, args...))
	if err != nil {
		return "", fmt.Errorf("encode args: %w", err)
	}
	return string(encoded), nil
}

// Up creates providers with the default ones and, when agents still hold launch settings, gives every agent a provider
// that starts the same command line: the default provider of its kind, or one additional provider per other command
// line, named "<kind name> (n)" in the order the agents appear. Nothing changes when any row cannot be read.
func (*Migrate1795850875) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		hasProfile, err := hasColumn(tx, "agents", "profile")
		if err != nil {
			return err
		}
		statements := []string{createProvidersTable, seedDefaultProviders}
		if hasProfile {
			// no agent uses providers yet; this version must have its own definition, not the one the initial schema created
			statements = append([]string{`DROP TABLE IF EXISTS providers`}, statements...)
		}
		for _, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create providers: %w", err)
			}
		}
		if hasProfile {
			if err := moveLaunchSettings(tx); err != nil {
				return err
			}
		}
		if err := tx.Exec(createAgentsProviderIndex).Error; err != nil {
			return fmt.Errorf("index agents: %w", err)
		}
		return nil
	})
}

// moveLaunchSettings records the provider of every agent in a mapping table and rebuilds agents from it. sessions
// references agents(name), so it gives up that key while agents is rebuilt and is rebuilt again to take it back:
// dropping a referenced agents table would clear every sessions.agent.
func moveLaunchSettings(tx *gorm.DB) error {
	if err := tx.Exec(`CREATE TABLE agent_provider_map (name TEXT PRIMARY KEY, provider_id INTEGER NOT NULL)`).Error; err != nil {
		return fmt.Errorf("create the provider map: %w", err)
	}
	if err := mapAgentsToProviders(tx); err != nil {
		return err
	}
	sessions := func(agentConstraint string) tableRebuild {
		return tableRebuild{
			table: "sessions", create: fmt.Sprintf(createProvidersSessionsTable, agentConstraint),
			columns: sessionColumns, selects: sessionColumns,
			after: []string{`CREATE UNIQUE INDEX idx_sessions_conversation ON sessions (chat_id, ifnull(thread_id, 0))`},
		}
	}
	for _, plan := range []tableRebuild{
		sessions(""),
		{
			table: "agents", create: createProvidersAgentsTable,
			columns: []string{"name", "provider_id", "model", "effort", "good_at", "enabled"},
			selects: []string{"name", "(SELECT m.provider_id FROM agent_provider_map m WHERE m.name = agents_legacy.name)", "model", "effort", "good_at", "enabled"},
		},
		sessions(sessionsAgentKey),
	} {
		if err := rebuildTable(tx, plan); err != nil {
			return err
		}
	}
	if err := tx.Exec(`DROP TABLE agent_provider_map`).Error; err != nil {
		return fmt.Errorf("drop the provider map: %w", err)
	}
	return nil
}

// mapAgentsToProviders fills agent_provider_map, creating the additional providers.
func mapAgentsToProviders(tx *gorm.DB) error {
	var agents []formerAgent
	if err := tx.Raw(`SELECT name, profile, command, args_json FROM agents ORDER BY rowid`).Scan(&agents).Error; err != nil {
		return fmt.Errorf("read agents: %w", err)
	}
	additional := map[[3]string]int64{}
	for _, agent := range agents {
		kind, isKnown := formerKinds[agent.Profile]
		if !isKnown {
			return fmt.Errorf("agent %q has the unknown profile %q; fix the row before migrating", agent.Name, agent.Profile)
		}
		command, args, err := agent.launch(kind)
		if err != nil {
			return err
		}
		defaultArgs, err := encodeArgs(kind.args)
		if err != nil {
			return err
		}
		var providerID int64
		switch key := [3]string{agent.Profile, command, args}; {
		case command == kind.command && args == defaultArgs:
			if providerID, err = defaultProviderID(tx, agent.Profile); err != nil {
				return err
			}
		case additional[key] != 0:
			providerID = additional[key]
		default:
			if providerID, err = addProvider(tx, agent.Profile, kind, command, args); err != nil {
				return err
			}
			additional[key] = providerID
		}
		if err := tx.Exec(`INSERT INTO agent_provider_map (name, provider_id) VALUES (?, ?)`, agent.Name, providerID).Error; err != nil {
			return fmt.Errorf("map agent %q: %w", agent.Name, err)
		}
	}
	return nil
}

// defaultProviderID is the provider of a kind with the smallest id.
func defaultProviderID(tx *gorm.DB, kind string) (int64, error) {
	var ids []int64
	if err := tx.Raw(`SELECT id FROM providers WHERE kind = ? ORDER BY id LIMIT 1`, kind).Scan(&ids).Error; err != nil {
		return 0, fmt.Errorf("find the default %s provider: %w", kind, err)
	}
	if len(ids) == 0 {
		return 0, fmt.Errorf("there is no default %s provider", kind)
	}
	return ids[0], nil
}

// addProvider stores a provider with an explicit command and args under the first free numbered name of its kind.
func addProvider(tx *gorm.DB, kind string, defaults providerKind, command, args string) (int64, error) {
	for number := 2; ; number++ {
		name := fmt.Sprintf("%s (%d)", defaults.name, number)
		var taken int64
		if err := tx.Raw(`SELECT COUNT(*) FROM providers WHERE name = ?`, name).Scan(&taken).Error; err != nil {
			return 0, fmt.Errorf("check the provider name %q: %w", name, err)
		}
		if taken > 0 {
			continue
		}
		var id int64
		if err := tx.Raw(`INSERT INTO providers (kind, name, command, args_json) VALUES (?, ?, ?, ?) RETURNING id`, kind, name, command, args).Scan(&id).Error; err != nil {
			return 0, fmt.Errorf("add the provider %q: %w", name, err)
		}
		return id, nil
	}
}
