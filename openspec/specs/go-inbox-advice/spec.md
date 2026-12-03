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
### Requirement: Untrusted turns need a backend that asks before every tool

A turn whose prompt contains untrusted inbox content, other than an advice discussion turn, SHALL start only on a backend that both declares permission-gate enforcement and supports asking before every tool. Any other backend SHALL be refused with the gated-agent error before a process starts, and the refusal SHALL be recorded where that operation records its failures. Inbox support reported by the setup agents API SHALL follow the same rule. Advice discussion turns SHALL follow `advice-discussion-session`.

#### Scenario: Cursor brain with advice analysis

- **GIVEN** the brain agent uses a cursor provider
- **WHEN** an advice analysis turn would start
- **THEN** no process starts and the operation fails with the gated-agent error

#### Scenario: Claude Code still allowed

- **GIVEN** the analysis agent uses a claude-code provider
- **WHEN** an advice analysis turn starts
- **THEN** it runs with every tool requiring permission

#### Scenario: Setup reports limited inbox support

- **WHEN** the console requests `GET /settings/api/setup/agents`
- **THEN** `cursor` and `agy` report inbox support false


<!-- @trace
source: advice-discussion-own-session
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_thread.go
  - cmd/rdbms/migrate/files/1796259000_create_inbox_advice_sessions.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_session.go
  - domain/agent/gate.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_session.go
  - domain/permission/secret.go
  - domain/relay/relay.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/discussion.go
  - telebrain-desktop.zip
tests:
  - cmd/rdbms/migrate/advice_sessions_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/inbox_advice_thread_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_session_test.go
  - database/repository/inbox_advice_thread_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/permission/secret_test.go
  - domain/relay/relay_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_session_test.go
  - services/brain/advice_test.go
  - services/brain/secret_internal_test.go
  - services/conversation/route_test.go
  - services/events/tables_test.go
  - services/inbox/advice_await_test.go
-->

---
### Requirement: Codex runs isolated inbox analysis turns without shell or write access

A codex turn for the digest classifier, advice analysis, advice re-evaluation or group re-evaluation SHALL start a new thread that is never resumed, SHALL run with codex's read-only sandbox and approvals never requested, SHALL NOT pass the bypass flag, SHALL disable codex's shell and other built-in local tools and web search through codex flags, SHALL NOT load the user's codex configuration file, and SHALL NOT mount the telebrain MCP server. Advice discussion turns on codex SHALL follow `advice-discussion-session`. Other codex turns SHALL keep their current flags. The codex limitation text SHALL warn the operator to watch for prompt injection in chats.

#### Scenario: Advice analysis on codex

- **GIVEN** the analysis agent uses a codex provider
- **WHEN** an advice analysis turn runs
- **THEN** the codex process starts a new thread with `--sandbox read-only`, the built-in tools disabled, `--ignore-user-config`, no telebrain MCP server, and without `--dangerously-bypass-approvals-and-sandbox`, and the analysis completes

#### Scenario: No file is changed

- **WHEN** the model in that turn tries to create or modify a file
- **THEN** no file is created or modified

#### Scenario: Codex discussion runs like the home session

- **GIVEN** the brain agent uses a codex provider
- **WHEN** an operator reply to an advice starts a discussion turn
- **THEN** the turn runs in the session of that advice with the flags of a home conversation session

#### Scenario: Ordinary turn unchanged

- **WHEN** a normal brain conversation turn runs on codex
- **THEN** the process is started with the same flags as before

<!-- @trace
source: advice-discussion-own-session
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice_thread.go
  - cmd/rdbms/migrate/files/1796259000_create_inbox_advice_sessions.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - database/repository/inbox_advice_session.go
  - domain/agent/gate.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_session.go
  - domain/permission/secret.go
  - domain/relay/relay.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/secret.go
  - services/conversation/discussion.go
  - services/conversation/service.go
  - services/inbox/discussion.go
  - telebrain-desktop.zip
tests:
  - cmd/rdbms/migrate/advice_sessions_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/inbox_advice_thread_test.go
  - controllers/inbox/controller_test.go
  - database/repository/inbox_advice_session_test.go
  - database/repository/inbox_advice_thread_command_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/permission/secret_test.go
  - domain/relay/relay_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_secret_test.go
  - services/brain/advice_session_test.go
  - services/brain/advice_test.go
  - services/brain/secret_internal_test.go
  - services/conversation/route_test.go
  - services/events/tables_test.go
  - services/inbox/advice_await_test.go
-->