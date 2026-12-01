## ADDED Requirements

### Requirement: AI Providers hold how a tool is launched

The system SHALL store AI Providers in table `providers`, each row with its own integer id, a `kind` among `claude-code`, `cursor`, `agy`, `kiro` and `codex`, a display name unique among providers, a command, an args list and environment variables. An empty command SHALL mean the kind's default command; a NULL args list SHALL mean the kind's default args and an empty list SHALL mean no args. More than one provider MAY share a kind. A new database and a migrated database SHALL each have one default provider per kind with an empty command, NULL args and no environment variables, named by the kind's display name (`Claude Code`, `Cursor`, `Antigravity`, `Kiro`, `Codex`). Launching an agent SHALL use its provider's effective command, args and environment variables, added to the process environment. The model catalog SHALL stay keyed by kind.

#### Scenario: Fresh database has five providers

- **WHEN** a new database is opened
- **THEN** `providers` has exactly one row per kind, each with empty command, NULL args and no environment variables

#### Scenario: Provider environment reaches the agent process

- **GIVEN** a `claude-code` provider with environment variable `CLAUDE_CONFIG_DIR=D:\claude-work`
- **WHEN** an agent using that provider starts
- **THEN** the agent process sees `CLAUDE_CONFIG_DIR` set to `D:\claude-work`

### Requirement: Agents reference a provider

Table `agents` SHALL reference a provider by `provider_id` and SHALL hold only the agent name, provider id, model, effort, good-at text and enabled flag. An agent SHALL NOT carry its own command, args or environment variables. Saving an agent whose provider id does not exist SHALL be rejected.

#### Scenario: Agent without launch fields

- **WHEN** the settings API returns an agent
- **THEN** it has `provider_id`, `model`, `effort`, `good_at` and `enabled`, and no `command`, `args` or `profile`

#### Scenario: Unknown provider rejected

- **WHEN** a settings save names an agent with a `provider_id` that does not exist
- **THEN** the save is rejected and stored settings are unchanged

### Requirement: Migration groups agents into providers without changing behavior

Opening a database whose `agents` rows still carry `profile`, `command` and `args_json` SHALL, through a versioned migration, create the five default providers and assign each agent a provider. An agent whose effective command and args equal its kind's defaults SHALL reference that kind's default provider. Agents of the same kind sharing another effective command and args SHALL reference one additional provider of that kind with that command and args, named with the kind's display name followed by ` (2)`, ` (3)` and so on. Every agent's effective launch command and args after the migration SHALL equal those before it, and no agent SHALL be removed.

#### Scenario: Default agents join the default provider

- **GIVEN** three `claude-code` agents whose command is `claude-agent-acp` and args are `--allowedTools mcp__*`
- **WHEN** the database is opened
- **THEN** all three reference the default `Claude Code` provider

#### Scenario: Custom command gets its own provider

- **GIVEN** a `claude-code` agent whose command is `D:\tools\claude-agent-acp.cmd`
- **WHEN** the database is opened
- **THEN** it references a new provider `Claude Code (2)` with that command, and its effective launch is unchanged

### Requirement: Provider environment variables are secrets

The settings API SHALL return every provider environment variable with its name and the secret mask as its value. A save that carries the secret mask as a value SHALL keep the stored value of that variable. Environment variable values SHALL NOT be written to logs.

#### Scenario: Value masked on read

- **GIVEN** a provider variable `ANTHROPIC_API_KEY` with a stored value
- **WHEN** the settings API is read
- **THEN** the variable is listed with the secret mask as its value

#### Scenario: Masked value kept on save

- **WHEN** settings are saved with that variable's value equal to the secret mask
- **THEN** the stored value is unchanged

### Requirement: Settings API carries providers

The settings JSON SHALL contain `providers` as a list of objects with `id`, `kind`, `name`, `command`, `args` (null for defaults) and `env`, and SHALL contain `agents` keyed by name with `provider_id`, `model`, `effort`, `good_at` and `enabled`. A save containing an agent `command`, `args` or `profile` SHALL be rejected as an unknown field.

#### Scenario: Old agent shape rejected

- **WHEN** a settings save contains an agent with `command`
- **THEN** the save is rejected with the unknown-field error

## MODIFIED Requirements

### Requirement: Agent args null means profile defaults

In table `providers`, a SQL `NULL` `args_json` SHALL mean use the kind's default args. A JSON array value including `[]` SHALL mean the explicit args list. An empty-string `command` SHALL mean use the kind's default command.

#### Scenario: Null args_json uses kind defaults

- **GIVEN** a provider row with `kind` `cursor`, `command` empty string, and `args_json` NULL
- **WHEN** an agent using it resolves its effective spawn argv
- **THEN** command and args match the cursor defaults

#### Scenario: Empty array args_json is explicit

- **GIVEN** a provider row with `args_json` `[]`
- **WHEN** an agent using it resolves its effective args
- **THEN** the effective args list is empty, not the kind defaults
