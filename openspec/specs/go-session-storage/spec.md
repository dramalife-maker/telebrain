# go-session-storage Specification

## Purpose

Defines how the Go implementation stores conversation sessions and agent settings in SQLite: typed identifiers, one main-chat session per chat, an agent link that survives agent removal, and the brain behavior when that link is empty. It exists so the Go database can evolve its own schema independently of the Rust implementation.

## Requirements

### Requirement: Session identifiers are stored as integers

The `sessions` table SHALL store `chat_id` and `thread_id` as INTEGER columns, with `thread_id` NULL meaning the main chat of that conversation. The session repository SHALL accept and return identifiers as decimal text at its boundary, and `GET /api/sessions` SHALL keep returning `chat_id` and `thread_id` as JSON strings.

#### Scenario: API output keeps string identifiers

- **GIVEN** a stored session with `chat_id` -1002346896729 and `thread_id` 1348
- **WHEN** a client calls `GET /api/sessions`
- **THEN** the response item carries `"chat_id":"-1002346896729"` and `"thread_id":"1348"` as strings

#### Scenario: Main chat session has a NULL thread

- **WHEN** a session is written for chat 975702961 without a thread
- **THEN** the stored `thread_id` is NULL and the API returns `"thread_id":null`

#### Scenario: A non-numeric identifier is rejected

- **WHEN** the session repository is asked to read or write a session whose `chat_id` text is not a decimal integer
- **THEN** it returns an error and does not write any row

---
### Requirement: One main-chat session per chat

The database SHALL guarantee at most one session row per `(chat_id, thread_id)`, treating a NULL `thread_id` as one value, through a unique index on `(chat_id, ifnull(thread_id, 0))`. Writing a session that already exists SHALL update that row in place.

#### Scenario: Second main-chat row is refused by the database

- **GIVEN** a session row for chat 1001 with a NULL `thread_id`
- **WHEN** a second row for chat 1001 with a NULL `thread_id` is inserted directly
- **THEN** the insert fails with a uniqueness error

#### Scenario: Upsert updates the existing row

- **GIVEN** a session row for chat 1001 and thread 42
- **WHEN** the session is written again with a different agent session id
- **THEN** the table still holds exactly one row for that key and it carries the new agent session id

---
### Requirement: Agent session id column is agent neutral

The `sessions` table SHALL name the provider session identifier column `agent_session_id`, and the Go session record SHALL expose it as `AgentSessionID`. `GET /api/sessions` SHALL keep exposing it under the JSON key `acp_session_id`.

#### Scenario: Column and API names

- **WHEN** the schema of `sessions` is inspected after migration and `GET /api/sessions` is called
- **THEN** the table has `agent_session_id` and no `acp_session_id` column, and each API item has the key `acp_session_id`

---
### Requirement: Session agent is a nullable reference to a configured agent

The `sessions.agent` column SHALL be NULL-able and SHALL reference `agents(name)` with `ON UPDATE CASCADE ON DELETE SET NULL`. Removing an agent SHALL leave its session rows in place with `agent` NULL and every other column, including `summary`, unchanged.

#### Scenario: Deleting an agent clears the reference only

- **GIVEN** an agent `cursor` and a session that references it and holds a summary
- **WHEN** the agent row is deleted
- **THEN** the session row still exists, its `agent` is NULL, and its `summary` and `agent_session_id` are unchanged

#### Scenario: API shows an empty agent as null

- **GIVEN** a session whose `agent` is NULL
- **WHEN** a client calls `GET /api/sessions`
- **THEN** that item carries `"agent":null`

#### Scenario: A session cannot reference an unknown agent

- **WHEN** a session row is inserted with an `agent` that is not in `agents`
- **THEN** the insert fails with a foreign key error

---
### Requirement: Brain falls back to the default agent when the session agent is empty

When the brain opens a conversation whose stored session has a NULL `agent`, it SHALL resolve the configured default brain agent, SHALL NOT attempt to resume the stored `agent_session_id`, SHALL open a new agent session, and SHALL inject the stored summary and memories as it does for any new session. After opening, the stored row SHALL name the agent that was actually used.

#### Scenario: Empty agent opens a new session with the summary

- **GIVEN** a stored session with NULL `agent`, an `agent_session_id`, and a summary, and a configured default brain agent
- **WHEN** a message arrives for that conversation
- **THEN** the default agent's backend is asked to open a new session and is not asked to resume, the summary is delivered in the introduction, and the stored `agent` becomes the default agent's name

#### Scenario: Recorded agent still resumes

- **GIVEN** a stored session whose `agent` names a configured agent
- **WHEN** a message arrives for that conversation
- **THEN** that agent's backend is asked to resume the stored `agent_session_id` first

---
### Requirement: Saving settings preserves unchanged agents

Saving the settings SHALL update agents in place by name: it SHALL insert agents that are new, update agents whose fields changed, and delete only the agents that are absent from the saved settings. Saving settings SHALL NOT delete and recreate an agent that is present both before and after the save.

#### Scenario: Saving the same agents keeps every session agent

- **GIVEN** agents `claude-code` and `cursor`, and sessions that reference both
- **WHEN** the settings are saved with the same two agents
- **THEN** every session still references its agent and no session summary is lost

#### Scenario: Removing an agent from the settings

- **GIVEN** agents `claude-code` and `cursor`, and a session that references `cursor`
- **WHEN** the settings are saved without `cursor`
- **THEN** the `cursor` row is gone and the session's `agent` is NULL

#### Scenario: Editing an agent keeps its sessions

- **GIVEN** an agent `claude-code` with model `haiku` and a session that references it
- **WHEN** the settings are saved with model `sonnet` for `claude-code`
- **THEN** the agent's model is `sonnet` and the session still references `claude-code`

---
### Requirement: Migration preserves existing session data

The migration that creates the new `sessions` shape SHALL keep every existing session row: identifiers are converted from text to integers, a stored `agent` that is not in `agents` becomes NULL, and of several rows that collide on `(chat_id, ifnull(thread_id, 0))` only the most recently updated one is kept. A `chat_id` or `thread_id` that is not a decimal integer SHALL abort the migration and leave the old table untouched. Running the migration again SHALL change nothing.

#### Scenario: Legacy rows are converted

- **GIVEN** a legacy `sessions` table with text `chat_id` "-1002346896729", `thread_id` "1348", agent "cursor" present in `agents`, a summary and `acp_session_id` "abc"
- **WHEN** the migrations run
- **THEN** one row exists with integer `chat_id` -1002346896729, `thread_id` 1348, `agent` "cursor", the same summary, and `agent_session_id` "abc"

#### Scenario: Agent missing from agents becomes NULL

- **GIVEN** a legacy session row whose agent "retired" is not in `agents`
- **WHEN** the migrations run
- **THEN** the row survives with `agent` NULL

#### Scenario: Duplicate main-chat rows collapse to the newest

- **GIVEN** two legacy rows for chat "1001" with NULL `thread_id`, updated at 2026-11-01 and 2026-11-05
- **WHEN** the migrations run
- **THEN** one row remains and it is the 2026-11-05 row

#### Scenario: Non-numeric identifier aborts

- **GIVEN** a legacy row whose `chat_id` is "abc"
- **WHEN** the migrations run
- **THEN** the migration returns an error naming the row and the old `sessions` table is unchanged

#### Scenario: Second run is a no-op

- **WHEN** the migrations run twice on the same database
- **THEN** the second run reports nothing to migrate and the data is unchanged

---
### Requirement: Provider kind is constrained in the database

The `providers.kind` column SHALL accept only `claude-code`, `cursor`, `codex`, `agy` and `kiro`, enforced by a CHECK constraint.

#### Scenario: Unknown kind is refused

- **WHEN** a provider row is inserted with kind `unknown`
- **THEN** the insert fails with a constraint error

<!-- @trace
source: ai-provider-entity
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/query/list_brain_profiles.go
  - cmd/rdbms/migrate/files/1795181516_update_agents_table.go
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/providers.go
  - controllers/setup/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - pkg/rdbms/open.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/registry.go
  - services/agent/resolver.go
  - services/events/tables.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/detail.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - cmd/rdbms/migrate/sessions_schema_test.go
  - contract-tests/ai_provider_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/resume_rederive_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/settings/providers_test.go
  - controllers/setup/controller_test.go
  - database/repository/session_test.go
  - database/repository/settings_agents_test.go
  - database/repository/settings_providers_test.go
  - database/repository/settings_test.go
  - database/repository/todo_integrity_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - pkg/rdbms/open_log_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/events/tables_test.go
  - services/supervisor/supervisor_test.go
-->