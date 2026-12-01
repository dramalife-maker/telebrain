## ADDED Requirements

### Requirement: Migration removes Kiro data and repoints its references

A migration SHALL remove all Kiro data in one transaction. Kiro agents are the agents whose provider has kind `kiro`, matched by joining `agents` to `providers`, never by agent name. Before deleting, it SHALL repoint every reference to a Kiro agent — `app_settings.brain_agent`, and `schedules.agent_type` and `followups.agent_type` in every status — to the replacement agent, SHALL set the model and effort fields of each repointed record (`brain_model`, `brain_effort`, `schedules.agent_model`, `followups.agent_model`) to NULL, and SHALL write one `audit_log` row per repointed record naming the table, the record id, the old agent and the new agent, with `created_at` in the offset format used by other migrations. It SHALL then delete sessions whose agent is a Kiro agent, `agent_models` rows with profile `kiro`, Kiro agents, and providers with kind `kiro`, and finally SHALL rebuild `providers` without `kiro` in the allowed values of `kind`, keeping its AUTOINCREMENT sequence, its foreign keys from `agents` and `sessions`, and their indexes.

The replacement agent SHALL be, among enabled agents on providers of kind `claude-code`, the one named `claude-code`, otherwise the first by name. If there is none, the migration SHALL create one — after deleting Kiro agents — named `claude-code` (or the next free numbered name) on the claude-code provider with the smallest id, with no model or effort; if no claude-code provider exists it SHALL first create one with default command and arguments and a free name. The replacement agent SHALL be created only when at least one reference needs repointing. On a database with no Kiro data the migration SHALL change nothing except the allowed values, and SHALL skip the rebuild when `providers` already excludes `kiro`.

#### Scenario: Brain and schedule pointed at a Kiro agent

- **GIVEN** a temporary database where `brain_agent` is a Kiro agent with a model set, an active schedule and a done followup use that agent, and an enabled agent `claude-code` exists on the Claude Code provider
- **WHEN** the migration runs
- **THEN** `brain_agent`, the schedule and the followup use `claude-code` with NULL model and effort, three `audit_log` rows describe the changes, and no provider, agent, session or model row for Kiro remains

#### Scenario: No usable claude-code agent

- **GIVEN** a temporary database with a Kiro agent referenced by `brain_agent`, and the only agent on the Claude Code provider is disabled
- **WHEN** the migration runs
- **THEN** a new enabled agent is created on the Claude Code provider and `brain_agent` points to it

#### Scenario: Database without Kiro data

- **GIVEN** a temporary database with no Kiro provider rows
- **WHEN** the migration runs
- **THEN** all other rows are unchanged, no agent is created, and a provider with kind `kiro` can no longer be inserted

## MODIFIED Requirements

### Requirement: AI Providers hold how a tool is launched

The system SHALL store AI Providers in table `providers`, each row with its own integer id, a `kind` among `claude-code`, `cursor`, `agy` and `codex`, a display name unique among providers, a command, an args list and environment variables. An empty command SHALL mean the kind's default command; a NULL args list SHALL mean the kind's default args and an empty list SHALL mean no args. More than one provider MAY share a kind. A new database and a migrated database SHALL each have one default provider per kind with an empty command, NULL args and no environment variables, named by the kind's display name (`Claude Code`, `Cursor`, `Antigravity`, `Codex`). Launching an agent SHALL use its provider's effective command, args and environment variables, added to the process environment. The model catalog SHALL stay keyed by kind.

#### Scenario: Fresh database has four providers

- **WHEN** a new database is opened
- **THEN** `providers` has exactly one row per kind, each with empty command, NULL args and no environment variables

#### Scenario: Provider environment reaches the agent process

- **GIVEN** a `claude-code` provider with environment variable `CLAUDE_CONFIG_DIR=D:\claude-work`
- **WHEN** an agent using that provider starts
- **THEN** the agent process sees `CLAUDE_CONFIG_DIR` set to `D:\claude-work`
