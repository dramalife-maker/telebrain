# agent-config-at-session Specification

## Purpose

TBD - created by archiving change 'agent-config-at-session'. Update Purpose after archive.

## Requirements

### Requirement: Open or rebuild ACP session reads agent row from SQLite

When the system opens a new ACP session or force-rebuilds one for a named agent (chat open/rebuild paths including `/reset` and `/agent`, and each scheduler agent run), it SHALL load that agent's row and its provider's row from SQLite at that moment and SHALL use the provider's kind, effective command, effective args and environment variables, and the agent's `model` and `effort`, to construct the backend and session options. The system MUST NOT use the process-start in-memory catalog as the source of kind, command or environment for those open/rebuild paths.

#### Scenario: Provider change without process restart

- **WHEN** the running process still holds an in-memory catalog entry for agent `crm-devops` using an `agy` provider
- **AND** the `agents` row for `crm-devops` has been updated to reference the `Cursor` provider without an apply-and-restart
- **AND** the system opens a new ACP session for `crm-devops`
- **THEN** the spawned ACP command uses the cursor defaults (`agent` with `acp` args) rather than `agy`

#### Scenario: Live slot unchanged until rebuild

- **WHEN** a chat thread already holds a live ACP session for an agent
- **AND** the agent or its provider row is updated
- **AND** a new user message arrives without force-rebuild and before session TTL expiry
- **THEN** the system continues the existing live session and does not spawn a replacement ACP process solely because of the table update


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: Missing or disabled agent row fails session open

When resolving an agent name for an open/rebuild path, if no `agents` row exists for that name or the row has `enabled = 0`, the system SHALL fail the session open, SHALL surface an error to the chat reply or scheduler error path as applicable, and MUST NOT silently substitute the brain default agent.

#### Scenario: Disabled agent cannot open

- **WHEN** the `agents` row for name `crm-devops` has `enabled = 0`
- **AND** the system attempts to open a new ACP session for `crm-devops`
- **THEN** session open fails with an error indicating the agent is unavailable
- **AND** no ACP process is spawned for a different agent name as a fallback


<!-- @trace
source: agent-config-at-session
updated: 2026-08-27
code:
  - src/scheduler.rs
  - src/agents/mod.rs
  - src/db/settings.rs
  - src/main.rs
  - src/agents/resolve.rs
  - src/brain.rs
  - src/mcp/tools.rs
-->

---
### Requirement: Scheduler agent runs use the same SQLite resolution

Each scheduler job of kind agent that opens an ACP session SHALL resolve the job's agent type through the same SQLite `agents` row load and backend construction used by chat open/rebuild. A per-job `agent_model` override, when present, SHALL still override the model from the agent row.

#### Scenario: Schedule picks up model NULL from DB

- **WHEN** a schedule row names agent type `crm-devops` and has no `agent_model` override
- **AND** the SQLite `agents` row for `crm-devops` has `model` NULL
- **AND** the schedule fires and opens an ACP session
- **THEN** `OpenSessionOptions.model` is absent

<!-- @trace
source: agent-config-at-session
updated: 2026-08-27
code:
  - src/scheduler.rs
  - src/agents/mod.rs
  - src/db/settings.rs
  - src/main.rs
  - src/agents/resolve.rs
  - src/brain.rs
  - src/mcp/tools.rs
-->