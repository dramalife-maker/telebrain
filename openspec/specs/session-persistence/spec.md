# session-persistence Specification

## Purpose

TBD - created by archiving change 'runs-to-sessions-migration'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/sessions.rs`（`SessionRegistry`／`SessionSlot`，
記憶體登記表）、`src/db/store.rs`（`sessions` 表，非 task 導向的 runs 表）、`src/brain.rs`
（`ensure_slot` 的被動 resume-then-open-new 邏輯、`run_in_thread` 平行處理各 topic、
不落執行歷史）。

## Requirements

### Requirement: Sessions are persisted in a dedicated table, not the task-oriented runs table

The system SHALL persist each `(chat_id, thread_id)` session's `acp_session_id`, `agent`, `project_id`, and optional `summary` in a `sessions` table. The `summary` column SHALL be NULL-able text holding at most one overwriteable continuation summary for that key. The system SHALL NOT use the `runs` table for this purpose, and the `runs` table SHALL be removed. When the system upserts a sessions row for reasons other than writing a new summary, it SHALL preserve any previously stored non-NULL `summary` for that key.

#### Scenario: A new session is persisted after opening

- **WHEN** a session is opened for a `(chat_id, thread_id)` that has no existing `sessions` row
- **THEN** a row is written to `sessions` recording that `chat_id`, `thread_id`, `acp_session_id`, `agent`, and `project_id`

#### Scenario: The runs table no longer exists

- **WHEN** the database schema is inspected
- **THEN** no `runs` table is defined

#### Scenario: Session summary can be stored and overwritten

- **WHEN** the system writes a non-empty continuation summary for an existing `(chat_id, thread_id)` sessions row
- **THEN** that row's `summary` column equals the new text
- **AND** a later non-empty summary write for the same key replaces the previous value

#### Scenario: Unrelated session upsert preserves summary

- **WHEN** a sessions row already has a non-NULL `summary`
- **AND** the system upserts that row to update `acp_session_id`, `agent`, or `project_id` without a new summary write
- **THEN** the row's `summary` remains the previous value


<!-- @trace
source: session-reset-summary
updated: 2026-08-09
code:
  - src/chat/telegram.rs
  - src/db/store.rs
  - src/main.rs
  - src/db/schema.sql
  - src/brain.rs
  - README.md
  - src/agents/acp.rs
-->

---
### Requirement: Sessions resume passively, not eagerly on startup

Telebrain SHALL NOT resume any persisted session when the process starts. A session SHALL only be resumed when a message or slash-command trigger arrives for its `(chat_id, thread_id)`.

#### Scenario: Startup does not resume any session

- **WHEN** telebrain starts and `sessions` contains rows from a previous run
- **THEN** no `AgentBackend.resume_session()` call is made during startup

#### Scenario: A message triggers resume for its own thread only

- **WHEN** a message arrives for a `(chat_id, thread_id)` that has a `sessions` row but no live in-memory session
- **THEN** the system calls `resume_session()` using that row's `acp_session_id` and `agent`
- **AND** no other `(chat_id, thread_id)` with a `sessions` row is resumed as a side effect


<!-- @trace
source: runs-to-sessions-migration
updated: 2026-08-05
code:
  - src/telebrain/chat/telegram.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/db/userdata.py
  - src/telebrain/db/schema.sql
  - uv.lock
  - src/telebrain/db/store.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/base.py
  - src/telebrain/projects.py
  - src/telebrain/mcp/server.py
  - src/telebrain/sessions.py
  - src/telebrain/mcp/relay.py
  - README.md
tests:
  - tests/test_sessions_store.py
  - tests/test_schema_schedules.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_commands.py
  - tests/test_mcp_tools.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_sessions.py
  - tests/test_executor.py
  - tests/test_session_persistence.py
  - tests/test_scheduler.py
  - tests/test_main.py
-->

---
### Requirement: A failed resume falls back to opening a fresh session silently

When `resume_session()` fails for a given `(chat_id, thread_id)`, the system SHALL open a new session for that key instead, and SHALL process the triggering message using the new session. The system SHALL NOT send the user a message stating that prior context was lost.

#### Scenario: Resume failure opens a fresh session

- **WHEN** `resume_session()` raises or fails for a `(chat_id, thread_id)` with a `sessions` row
- **THEN** the system calls `open_session()` for that key
- **AND** the triggering message is processed using the newly opened session
- **AND** the `sessions` row for that key is updated with the new `acp_session_id`

#### Scenario: No "memory lost" notice is sent

- **WHEN** a resume failure causes a fresh session to be opened
- **THEN** the reply the user receives contains no statement that prior conversation context was lost


<!-- @trace
source: runs-to-sessions-migration
updated: 2026-08-05
code:
  - src/telebrain/chat/telegram.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/db/userdata.py
  - src/telebrain/db/schema.sql
  - uv.lock
  - src/telebrain/db/store.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/base.py
  - src/telebrain/projects.py
  - src/telebrain/mcp/server.py
  - src/telebrain/sessions.py
  - src/telebrain/mcp/relay.py
  - README.md
tests:
  - tests/test_sessions_store.py
  - tests/test_schema_schedules.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_commands.py
  - tests/test_mcp_tools.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_sessions.py
  - tests/test_executor.py
  - tests/test_session_persistence.py
  - tests/test_scheduler.py
  - tests/test_main.py
-->

---
### Requirement: Thread routing feeds messages to the existing session instead of creating new run records

When a message arrives for a `thread_id` that already has an associated session, the system SHALL route that message to the existing session (resuming it first if it is not currently live) rather than creating a new persisted record for the message.

#### Scenario: A follow-up message in a topic reuses the topic's session

- **WHEN** a second message arrives in a topic whose `(chat_id, thread_id)` already has a `sessions` row
- **THEN** the system prompts the existing (or passively resumed) session with that message
- **AND** no new row is created to represent this message

#### Scenario: A busy session defers the new message

- **WHEN** a message arrives for a `(chat_id, thread_id)` whose session currently has an in-flight `prompt()` call
- **THEN** the system replies that the earlier work has not finished
- **AND** does not start a second concurrent `prompt()` call on that session


<!-- @trace
source: runs-to-sessions-migration
updated: 2026-08-05
code:
  - src/telebrain/chat/telegram.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/db/userdata.py
  - src/telebrain/db/schema.sql
  - uv.lock
  - src/telebrain/db/store.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/base.py
  - src/telebrain/projects.py
  - src/telebrain/mcp/server.py
  - src/telebrain/sessions.py
  - src/telebrain/mcp/relay.py
  - README.md
tests:
  - tests/test_sessions_store.py
  - tests/test_schema_schedules.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_commands.py
  - tests/test_mcp_tools.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_sessions.py
  - tests/test_executor.py
  - tests/test_session_persistence.py
  - tests/test_scheduler.py
  - tests/test_main.py
-->

---
### Requirement: Topics execute in parallel, not through a serialized queue

The system SHALL NOT serialize execution across different `(chat_id, thread_id)` sessions through a shared queue. Sessions for different threads SHALL be able to have `prompt()` calls in flight at the same time.

#### Scenario: Two topics run concurrently

- **WHEN** topic A's session has an in-flight `prompt()` call
- **AND** a message arrives for topic B, a different `(chat_id, thread_id)`
- **THEN** topic B's session begins processing its message without waiting for topic A to finish


<!-- @trace
source: runs-to-sessions-migration
updated: 2026-08-05
code:
  - src/telebrain/chat/telegram.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/db/userdata.py
  - src/telebrain/db/schema.sql
  - uv.lock
  - src/telebrain/db/store.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/base.py
  - src/telebrain/projects.py
  - src/telebrain/mcp/server.py
  - src/telebrain/sessions.py
  - src/telebrain/mcp/relay.py
  - README.md
tests:
  - tests/test_sessions_store.py
  - tests/test_schema_schedules.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_commands.py
  - tests/test_mcp_tools.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_sessions.py
  - tests/test_executor.py
  - tests/test_session_persistence.py
  - tests/test_scheduler.py
  - tests/test_main.py
-->

---
### Requirement: No durable history of past task executions is retained

The system SHALL NOT persist a queryable record of past task executions (their outcome status, output, or error) beyond what is visible in the Telegram topic's own message history. The `audit_log` table SHALL remain unaffected by this requirement.

#### Scenario: No queryable execution history exists

- **WHEN** the database schema is inspected after this change
- **THEN** there is no table or column that records a history of past task executions' outcomes independent of the Telegram messages already sent

#### Scenario: audit_log is unaffected

- **WHEN** a permission overreach attempt or scheduler error occurs
- **THEN** it is still recorded in `audit_log` exactly as before this change

<!-- @trace
source: runs-to-sessions-migration
updated: 2026-08-05
code:
  - src/telebrain/chat/telegram.py
  - src/telebrain/brain.py
  - src/telebrain/executor.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/db/userdata.py
  - src/telebrain/db/schema.sql
  - uv.lock
  - src/telebrain/db/store.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/base.py
  - src/telebrain/projects.py
  - src/telebrain/mcp/server.py
  - src/telebrain/sessions.py
  - src/telebrain/mcp/relay.py
  - README.md
tests:
  - tests/test_sessions_store.py
  - tests/test_schema_schedules.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_commands.py
  - tests/test_mcp_tools.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_sessions.py
  - tests/test_executor.py
  - tests/test_session_persistence.py
  - tests/test_scheduler.py
  - tests/test_main.py
-->

---
### Requirement: Existing databases gain a sessions.summary column on open

When telebrain opens an existing SQLite database whose `sessions` table lacks a `summary` column, it SHALL add a NULL-able `summary` TEXT column without dropping session rows. Rows that predate the column SHALL read as NULL summary until a summary is written.

#### Scenario: Legacy sessions table is migrated

- **WHEN** telebrain opens a database whose `sessions` table has no `summary` column
- **THEN** after open, the `sessions` table has a NULL-able `summary` TEXT column
- **AND** existing session rows remain queryable

<!-- @trace
source: session-reset-summary
updated: 2026-08-09
code:
  - src/chat/telegram.rs
  - src/db/store.rs
  - src/main.rs
  - src/db/schema.sql
  - src/brain.rs
  - README.md
  - src/agents/acp.rs
-->

---
### Requirement: Closing a topic deletes the persisted session row

When an admin successfully closes a topic via `/close`, the system SHALL delete the `sessions` table row for that `(chat_id, thread_id)`. After deletion, a later message or slash trigger for the same key MUST open or resume only by the normal passive path with no row present — i.e. open a fresh session — and MUST NOT use a previously stored `acp_session_id` for that key.

#### Scenario: /close removes the sessions row

- **GIVEN** a `sessions` row exists for `(A, 42)` with `acp_session_id = S1`
- **WHEN** `/close` succeeds for that topic
- **THEN** `get_session(A, 42)` returns no row

#### Scenario: Activity after /close does not resume S1

- **GIVEN** `/close` deleted the row for `(A, 42)` that had `acp_session_id = S1`
- **WHEN** a message arrives for `(A, 42)`
- **THEN** the system opens a new session
- **AND** the system MUST NOT call `resume_session` with `S1`

<!-- @trace
source: close-topic-command
updated: 2026-08-10
code:
  - README.md
  - src/brain.rs
  - src/commands.rs
  - src/main.rs
-->