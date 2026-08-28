# agent-config-at-session Specification

## Purpose

TBD - created by archiving change 'agent-config-at-session'. Update Purpose after archive.

## Requirements

### Requirement: Open or rebuild ACP session reads agent row from SQLite

When the system opens a new ACP session or force-rebuilds one for a named agent (chat `ensure_slot` open/rebuild paths including `/reset` and `/agent`, and each scheduler agent run), it SHALL load that agent's row from the SQLite `agents` table at that moment and SHALL use that row's `profile`, effective command, effective args, `model`, and `effort` to construct the backend and `OpenSessionOptions`. The system MUST NOT use the process-start in-memory agent catalog or the process-start backends map as the source of profile or command for those open/rebuild paths.

#### Scenario: Profile change without process restart

- **WHEN** the running process still holds an in-memory catalog entry for agent `crm-devops` with profile `kiro` and command `kiro-cli`
- **AND** the `agents` table row for `crm-devops` has been updated to profile `cursor` and command `agent` without an apply-and-restart
- **AND** the system opens a new ACP session for `crm-devops`
- **THEN** the spawned ACP command uses the cursor profile defaults (`agent` with `acp` args) rather than `kiro-cli`

##### Example: crm-devops kiro to cursor

- **GIVEN** in-memory catalog: `crm-devops` → profile=kiro, command=kiro-cli, model=claude-haiku-4.5
- **AND** SQLite row: `crm-devops` → profile=cursor, command=agent, args=["acp"], model=NULL
- **WHEN** a new session is opened for agent `crm-devops`
- **THEN** backend command is `agent` with args including `acp`
- **AND** `OpenSessionOptions.model` is absent (NULL)

#### Scenario: Live slot unchanged until rebuild

- **WHEN** a chat thread already holds a live ACP session for an agent
- **AND** the `agents` table row for that agent is updated
- **AND** a new user message arrives without force-rebuild and before session TTL expiry
- **THEN** the system continues the existing live session and does not spawn a replacement ACP process solely because of the table update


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