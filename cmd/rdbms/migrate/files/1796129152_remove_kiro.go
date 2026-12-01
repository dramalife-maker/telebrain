package files

import (
	"fmt"
	"log/slog"
	"strings"

	"gorm.io/gorm"
)

// Migrate1796129152 of the removal of Kiro, which is no longer a supported kind of AI provider
type Migrate1796129152 struct {
}

// GetDescription of Migrate
func (*Migrate1796129152) GetDescription() string {
	return "移除 Kiro：參照改指 claude-code Agent，刪除 Kiro 資料，providers.kind 不再接受 kiro"
}

// kiroAgents selects the names of the Kiro agents, which the provider of an agent tells, never its name.
const kiroAgents = `SELECT a.name FROM agents a JOIN providers p ON p.id = a.provider_id WHERE p.kind = 'kiro'`

// agentReference is a column that names an agent, with the model and effort columns that belong to that agent.
type agentReference struct {
	table   string
	column  string
	cleared []string
}

var agentReferences = []agentReference{
	{table: "app_settings", column: "brain_agent", cleared: []string{"brain_model", "brain_effort"}},
	{table: "schedules", column: "agent_type", cleared: []string{"agent_model"}},
	{table: "followups", column: "agent_type", cleared: []string{"agent_model"}},
}

// kiroRecord is a row that names a Kiro agent.
type kiroRecord struct {
	reference agentReference
	ID        int64
	Agent     string
}

// replacementAgent takes over the references to the Kiro agents; isNew means it has to be created.
type replacementAgent struct {
	name  string
	isNew bool
}

const createProvidersWithoutKiroTable = `CREATE TABLE providers (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	kind      TEXT    NOT NULL CHECK (kind IN ('claude-code', 'cursor', 'agy', 'codex')),
	name      TEXT    NOT NULL UNIQUE CHECK (length(trim(name)) > 0),
	command   TEXT    NOT NULL DEFAULT '',
	args_json TEXT    CHECK (args_json IS NULL OR (json_valid(args_json) AND json_type(args_json) = 'array')),
	env_json  TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(env_json) AND json_type(env_json) = 'object')
)`

const providerForeignKey = ` REFERENCES providers(id) ON DELETE RESTRICT`

// Up repoints every reference to a Kiro agent to a claude-code agent, deletes the Kiro sessions, models, agents and
// providers and rebuilds providers without the kiro kind, in one transaction. It logs how many references it
// repointed and how many providers it deleted. It is safe to run repeatedly.
func (*Migrate1796129152) Up(db *gorm.DB) error {
	var repointed int
	var removedProviders int64
	err := db.Transaction(func(tx *gorm.DB) error {
		records, err := kiroRecords(tx)
		if err != nil {
			return err
		}
		var replacement replacementAgent
		if len(records) > 0 {
			if replacement, err = chooseReplacement(tx); err != nil {
				return err
			}
		}
		for _, record := range records {
			if err := repoint(tx, record, replacement.name); err != nil {
				return err
			}
		}
		repointed = len(records)
		for _, statement := range []string{
			`DELETE FROM sessions WHERE agent IN (` + kiroAgents + `)`,
			`DELETE FROM agent_models WHERE profile = 'kiro'`,
			`DELETE FROM agents WHERE provider_id IN (SELECT id FROM providers WHERE kind = 'kiro')`,
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("delete the Kiro rows: %w", err)
			}
		}
		if replacement.isNew {
			if err := createReplacement(tx, replacement.name); err != nil {
				return err
			}
		}
		deletion := tx.Exec(`DELETE FROM providers WHERE kind = 'kiro'`)
		if deletion.Error != nil {
			return fmt.Errorf("delete the Kiro providers: %w", deletion.Error)
		}
		removedProviders = deletion.RowsAffected
		return forbidKiroKind(tx)
	})
	if err != nil {
		return err
	}
	slog.Info(fmt.Sprintf("移除 Kiro：改指 %d 筆、刪除 Provider %d 筆", repointed, removedProviders))
	return nil
}

// kiroRecords are the rows that name a Kiro agent, in the order of agentReferences and then of their ids.
func kiroRecords(tx *gorm.DB) ([]kiroRecord, error) {
	var records []kiroRecord
	for _, reference := range agentReferences {
		exists, err := hasColumn(tx, reference.table, reference.column)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		var rows []kiroRecord
		query := fmt.Sprintf(`SELECT id, %[2]s AS agent FROM %[1]s WHERE %[2]s IN (%[3]s) ORDER BY id`, reference.table, reference.column, kiroAgents)
		if err := tx.Raw(query).Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("find the Kiro references of %s: %w", reference.table, err)
		}
		for _, row := range rows {
			row.reference = reference
			records = append(records, row)
		}
	}
	return records, nil
}

// chooseReplacement is the enabled agent of a claude-code provider named claude-code, or else the first by name. When
// there is none it names a new one: claude-code or the first claude-code-<n> that no agent staying behind holds.
func chooseReplacement(tx *gorm.DB) (replacementAgent, error) {
	var names []string
	err := tx.Raw(`SELECT a.name FROM agents a JOIN providers p ON p.id = a.provider_id
		WHERE p.kind = 'claude-code' AND a.enabled != 0 ORDER BY a.name != 'claude-code', a.name LIMIT 1`).Scan(&names).Error
	if err != nil {
		return replacementAgent{}, fmt.Errorf("find a claude-code agent: %w", err)
	}
	if len(names) > 0 {
		return replacementAgent{name: names[0]}, nil
	}
	name, err := freeName(tx, `SELECT COUNT(*) FROM agents WHERE name = ? AND name NOT IN (`+kiroAgents+`)`, "claude-code", "claude-code-%d")
	if err != nil {
		return replacementAgent{}, err
	}
	return replacementAgent{name: name, isNew: true}, nil
}

// freeName is first, or else numbered with the smallest number from 2, for which countTaken counts no row.
func freeName(tx *gorm.DB, countTaken, first, numbered string) (string, error) {
	name := first
	for number := 2; ; number++ {
		var taken int64
		if err := tx.Raw(countTaken, name).Scan(&taken).Error; err != nil {
			return "", fmt.Errorf("check the name %q: %w", name, err)
		}
		if taken == 0 {
			return name, nil
		}
		name = fmt.Sprintf(numbered, number)
	}
}

// repoint makes record name the replacement, clears its model and effort and writes the change to audit_log.
func repoint(tx *gorm.DB, record kiroRecord, replacement string) error {
	assignments := []string{record.reference.column + " = ?"}
	for _, column := range record.reference.cleared {
		assignments = append(assignments, column+" = NULL")
	}
	update := fmt.Sprintf(`UPDATE %s SET %s WHERE id = ?`, record.reference.table, strings.Join(assignments, ", "))
	if err := tx.Exec(update, replacement, record.ID).Error; err != nil {
		return fmt.Errorf("repoint %s %d: %w", record.reference.table, record.ID, err)
	}
	content := fmt.Sprintf("移除 Kiro：%s %d 的 agent 由 %s 改指 %s", record.reference.table, record.ID, record.Agent, replacement)
	err := tx.Exec(`INSERT INTO audit_log (content, created_at) VALUES (?, strftime('%Y-%m-%d %H:%M:%S', 'now', '+8 hours') || '+08:00')`, content).Error
	if err != nil {
		return fmt.Errorf("record the change of %s %d: %w", record.reference.table, record.ID, err)
	}
	return nil
}

// createReplacement adds the agent on the claude-code provider with the smallest id, first adding a provider with the
// default command and args when there is none.
func createReplacement(tx *gorm.DB, name string) error {
	var providerIDs []int64
	if err := tx.Raw(`SELECT id FROM providers WHERE kind = 'claude-code' ORDER BY id LIMIT 1`).Scan(&providerIDs).Error; err != nil {
		return fmt.Errorf("find a claude-code provider: %w", err)
	}
	if len(providerIDs) == 0 {
		providerName, err := freeName(tx, `SELECT COUNT(*) FROM providers WHERE name = ?`, "Claude Code", "Claude Code (%d)")
		if err != nil {
			return err
		}
		var id int64
		if err := tx.Raw(`INSERT INTO providers (kind, name) VALUES ('claude-code', ?) RETURNING id`, providerName).Scan(&id).Error; err != nil {
			return fmt.Errorf("add the provider %q: %w", providerName, err)
		}
		providerIDs = []int64{id}
	}
	if err := tx.Exec(`INSERT INTO agents (name, provider_id) VALUES (?, ?)`, name, providerIDs[0]).Error; err != nil {
		return fmt.Errorf("add the agent %q: %w", name, err)
	}
	return nil
}

// forbidKiroKind rebuilds providers without the kiro kind, unless it has none already. agents references providers and
// sessions references agents, so each gives up its key while the table it references is rebuilt.
func forbidKiroKind(tx *gorm.DB) error {
	var allowing int64
	err := tx.Raw(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'providers' AND sql LIKE '%''kiro''%'`).Scan(&allowing).Error
	if err != nil {
		return fmt.Errorf("inspect providers: %w", err)
	}
	if allowing == 0 {
		return nil
	}
	sessions := func(agentConstraint string) tableRebuild {
		return tableRebuild{
			table: "sessions", create: fmt.Sprintf(createProvidersSessionsTable, agentConstraint),
			columns: sessionColumns, selects: sessionColumns,
			after: []string{`CREATE UNIQUE INDEX idx_sessions_conversation ON sessions (chat_id, ifnull(thread_id, 0))`},
		}
	}
	agents := func(create string) tableRebuild {
		columns := []string{"name", "provider_id", "model", "effort", "good_at", "enabled"}
		return tableRebuild{table: "agents", create: create, columns: columns, selects: columns, after: []string{createAgentsProviderIndex}}
	}
	providerColumns := []string{"id", "kind", "name", "command", "args_json", "env_json"}
	for _, plan := range []tableRebuild{
		sessions(""),
		agents(strings.Replace(createProvidersAgentsTable, providerForeignKey, "", 1)),
		{table: "providers", create: createProvidersWithoutKiroTable, columns: providerColumns, selects: providerColumns},
		agents(createProvidersAgentsTable),
		sessions(sessionsAgentKey),
	} {
		if err := rebuildTable(tx, plan); err != nil {
			return err
		}
	}
	return nil
}
