# go-inbox-advice Specification

## Purpose

Requires the Go reimplementation's proactive inbox advice to behave like the Rust implementation, as verified by the ninth contract test batch, with the conditional state writes and migration from `docs/design/go-inbox-db.md`.

## Requirements

### Requirement: Proactive advice parity

The Go implementation SHALL provide proactive advice with the same behavior and texts as the Rust implementation for every `inbox-proactive-advice` Requirement except the MTProto topic lookup: explicit opt-in, bounded analysis, structured isolated suggestions, batch ownership, bounded retries and expiry, serialized delivery to the operator home, direct-reply discussion context, readable source labels, language and evidence boundaries, re-evaluation after operator replies, home notification, leaving operator surfaces when resolved, untrusted open-suggestion data, inbound-only re-evaluation not resolving, counterpart follow-up notification, the Telegram add-to-todos button through the todo destination sink, and authorized button callbacks. The digest SHALL exclude sources owned by advice, and the inbox listing SHALL include advice.

#### Scenario: Advice contract tests

- **WHEN** the batch-nine `Test_Inbox_Advice_*` tests other than the discussion tests, and `Test_Inbox_TodoDestination_*`, run against the Go executable
- **THEN** they pass


<!-- @trace
source: go-inbox-advice
updated: 2026-11-23
code:
  - src/heartbeat.rs
-->

---
### Requirement: Untrusted inbox content never reaches an ungated agent

Every agent turn whose prompt contains untrusted inbox content (the digest classifier, the `mcp_agent` todo destination, advice analysis and re-evaluation, and advice discussion turns) SHALL run only on a backend that enforces the permission gate. When the resolved agent's backend bypasses permission requests (the codex headless backend), the turn SHALL NOT start, the operation SHALL fail with a clear error naming the agent and the reason, and the failure SHALL be recorded where that operation records its other failures. MCP tool permission checks for these turns SHALL match the server name exactly rather than by prefix.

#### Scenario: Codex brain with inbox analysis

- **GIVEN** `brain.agent` resolves to a codex agent
- **WHEN** an advice analysis, classifier or `mcp_agent` destination turn would start
- **THEN** no codex process is started and the operation fails with an error stating that untrusted inbox content requires a gated agent

#### Scenario: Prefix-named MCP server

- **GIVEN** the destination MCP server is named `todo` and another tool title belongs to server `todo2`
- **WHEN** the destination gate evaluates the `todo2` tool
- **THEN** the tool is denied


<!-- @trace
source: go-inbox-advice
updated: 2026-11-23
code:
  - src/heartbeat.rs
-->

---
### Requirement: Advice state writes are conditional

Every advice batch state change SHALL be a single conditional update as specified in `docs/design/go-inbox-db.md` section 6.1, so that an analysis result is discarded when the batch is no longer pending analysis, an expired batch is never returned to ready, a delivered batch is never overwritten as expired, dismiss and resolve cannot both be set, and batch creation relies on the source primary key for ownership.

#### Scenario: Analysis finishes after expiry

- **GIVEN** a batch whose analysis is in progress and which is expired before the analysis returns
- **WHEN** the analysis result is written
- **THEN** the write affects no row and the batch stays expired and is not delivered


<!-- @trace
source: go-inbox-advice
updated: 2026-11-23
code:
  - src/heartbeat.rs
-->

---
### Requirement: Advice tables are migrated from Rust data

Migration M-B SHALL rebuild the advice batch, input and message tables as specified in `docs/design/go-inbox-db.md` sections 6.2 to 6.4, converting Rust times to `+08:00`, applying the status corrections, dropping orphan inputs and messages, de-duplicating discussion messages, keeping AUTOINCREMENT high-water marks and stopping with the offending ids on non-numeric thread keys or duplicate sent deliveries.

#### Scenario: Rust advice data loads in Go

- **GIVEN** a Rust database with advice batches, inputs and messages using UTC times without offset
- **WHEN** M-B runs
- **THEN** every row loads through Go models, `PRAGMA foreign_key_check` reports nothing and a second run is a no-op

<!-- @trace
source: go-inbox-advice
updated: 2026-11-23
code:
  - src/heartbeat.rs
-->

---
### Requirement: Untrusted turns cannot read secret files

During a turn whose prompt contains untrusted inbox content, the permission gate SHALL refuse reads and searches that target database files (`*.db`, `*.db-wal`, `*.db-shm`, `*.db.bak-*`, `*.brain-replied`), session files (`*.session`, `*.session.tmp`, `telegram_user*.session*`), environment files (`.env`, `.env.*`), or any path with a `logs` or `webview` segment, even when the path lies inside a registered project folder. A refused read SHALL be recorded in the audit log. Turns without untrusted content SHALL be unaffected.

#### Scenario: Database inside a registered project

- **GIVEN** the project `telebrain` is registered at a folder that contains `telebrain.db`
- **WHEN** an advice discussion turn asks to read `telebrain.db`
- **THEN** the gate refuses the read and the audit log records it

#### Scenario: Ordinary source file still readable

- **WHEN** the same turn asks to read `README.md` in that project
- **THEN** the gate allows the read

#### Scenario: Normal turn unaffected

- **WHEN** a normal brain turn without untrusted content reads a file in a writable project
- **THEN** the existing rules apply unchanged

<!-- @trace
source: untrusted-read-excludes-secrets
updated: 2026-11-30
code:
  - AGENTS.md
  - CHANGELOG.md
  - domain/agent/agent.go
  - domain/permission/secret.go
  - services/agent/acp/ask.go
  - services/agent/acp/backend.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
tests:
  - domain/permission/secret_test.go
  - services/agent/acp/ask_internal_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/fake_agent_test.go
  - services/brain/advice_secret_test.go
  - services/brain/secret_internal_test.go
-->

---
### Requirement: Discussion turns use the read-only gate in every session

An advice discussion turn SHALL use the read-only discussion gate whether or not its conversation is bound to a project: only reads, searches and telebrain's own permitted MCP tools SHALL be allowed; execute, fetch, edit, move, delete and every other kind SHALL be refused; and reads SHALL be allowed only inside registered project folders and outside the secret-file patterns. Every operation that can touch files, run commands, reach the network or call an MCP tool during such a turn SHALL pass through this gate; an operation the agent performs without asking SHALL be prevented by how the agent is launched or by the server side.

#### Scenario: Bound session discussion cannot run commands

- **GIVEN** a conversation bound to the writable project `telebrain`
- **WHEN** an advice discussion turn in it requests an execute operation
- **THEN** the gate refuses it

#### Scenario: Bound session discussion cannot fetch

- **WHEN** that turn requests a fetch
- **THEN** the gate refuses it

#### Scenario: Unasked read is not possible

- **WHEN** the agent in that turn tries to read `telebrain.db` in its working directory without asking for permission
- **THEN** the content does not reach the agent

<!-- @trace
source: untrusted-turn-gate-hardening
updated: 2026-11-30
code:
  - AGENTS.md
  - CHANGELOG.md
  - domain/agent/agent.go
  - domain/inbox/advice_discussion.go
  - domain/project/project.go
  - domain/project/realpath.go
  - services/agent/acp/backend.go
  - services/agent/acp/profile.go
  - services/agent/acp/rpc.go
  - services/agent/isolated.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
  - services/mcp/general_tools.go
tests:
  - domain/inbox/advice_discussion_test.go
  - domain/project/realpath_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_session_test.go
  - services/brain/secret_internal_test.go
  - services/inbox/advice_test.go
  - services/inbox/classifier_test.go
  - services/mcp/general_tools_test.go
-->

---
### Requirement: Untrusted turns need a backend that asks before every tool

A turn whose prompt contains untrusted inbox content SHALL start only on a backend that both declares permission-gate enforcement and supports asking before every tool. Any other backend SHALL be refused with the gated-agent error before a process starts, and the refusal SHALL be recorded where that operation records its failures. Inbox support reported by the setup agents API SHALL follow the same rule.

#### Scenario: Cursor brain with advice analysis

- **GIVEN** the brain agent uses a cursor provider
- **WHEN** an advice analysis turn would start
- **THEN** no process starts and the operation fails with the gated-agent error

#### Scenario: Claude Code still allowed

- **GIVEN** the brain agent uses a claude-code provider
- **WHEN** an advice discussion turn starts
- **THEN** it runs with every tool requiring permission

#### Scenario: Setup reports limited inbox support

- **WHEN** the console requests `GET /settings/api/setup/agents`
- **THEN** `cursor` and `agy` report inbox support false

<!-- @trace
source: untrusted-turns-fail-closed
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - domain/agent/agent.go
  - domain/agent/gate.go
  - domain/settings/brain_probe.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/isolated.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/inbox/advice_agent.go
  - services/scheduledraft/drafter.go
  - services/todosync/suggest.go
tests:
  - contract-tests/setup_brain_test.go
  - domain/agent/gate_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_test.go
  - services/inbox/advice_test.go
  - services/inbox/classifier_test.go
  - services/scheduledraft/drafter_test.go
  - services/todosync/suggest_test.go
-->

---
### Requirement: Codex runs isolated inbox analysis turns without shell or write access

A codex turn for the digest classifier, advice analysis, advice re-evaluation or group re-evaluation SHALL start a new thread that is never resumed, SHALL run with codex's read-only sandbox and approvals never requested, SHALL NOT pass the bypass flag, SHALL disable codex's shell and other built-in local tools and web search through codex flags, SHALL NOT load the user's codex configuration file, and SHALL NOT mount the telebrain MCP server. Advice discussion turns on codex SHALL still be refused. Other codex turns SHALL keep their current flags. The codex limitation text SHALL warn the operator to watch for prompt injection in chats.

#### Scenario: Advice analysis on codex

- **GIVEN** the analysis agent uses a codex provider
- **WHEN** an advice analysis turn runs
- **THEN** the codex process starts a new thread with `--sandbox read-only`, the built-in tools disabled, `--ignore-user-config`, no telebrain MCP server, and without `--dangerously-bypass-approvals-and-sandbox`, and the analysis completes

#### Scenario: No file is changed

- **WHEN** the model in that turn tries to create or modify a file
- **THEN** no file is created or modified

#### Scenario: Discussion still refused

- **GIVEN** the brain agent uses a codex provider
- **WHEN** an operator reply to an advice would start a discussion turn
- **THEN** the turn is refused with the existing gated-agent error

#### Scenario: Ordinary turn unchanged

- **WHEN** a normal brain conversation turn runs on codex
- **THEN** the process is started with the same flags as before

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