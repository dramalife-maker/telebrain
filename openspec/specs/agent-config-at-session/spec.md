# agent-config-at-session Specification

## Purpose

TBD - created by archiving change 'agent-config-at-session'. Update Purpose after archive.

## Requirements

### Requirement: Open or rebuild ACP session reads agent row from SQLite

When the system opens a new ACP session or force-rebuilds one for a named agent (chat open/rebuild paths including `/reset` and `/agent`, and each scheduler agent run), it SHALL load that agent's row and its provider's row from SQLite at that moment and SHALL use the provider's kind, effective command, effective args and environment variables, and the agent's `model` and `effort`, to construct the backend and session options. The system MUST NOT use the process-start in-memory catalog as the source of kind, command or environment for those open/rebuild paths.

#### Scenario: Provider change without process restart

- **WHEN** the running process still holds an in-memory catalog entry for agent `crm-devops` using a `kiro` provider
- **AND** the `agents` row for `crm-devops` has been updated to reference the `Cursor` provider without an apply-and-restart
- **AND** the system opens a new ACP session for `crm-devops`
- **THEN** the spawned ACP command uses the cursor defaults (`agent` with `acp` args) rather than `kiro-cli`

#### Scenario: Live slot unchanged until rebuild

- **WHEN** a chat thread already holds a live ACP session for an agent
- **AND** the agent or its provider row is updated
- **AND** a new user message arrives without force-rebuild and before session TTL expiry
- **THEN** the system continues the existing live session and does not spawn a replacement ACP process solely because of the table update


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