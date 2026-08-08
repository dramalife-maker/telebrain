# brain-session-reload Specification

## Purpose

TBD - created by archiving change 'reload-session-after-permission-change'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/brain.rs`（`reload_session`）、`src/commands.rs`
（`take_reset`／`/reset` 的用法說明）。

## Requirements

### Requirement: User can force-reload the brain session via slash command

The system SHALL expose a Telegram slash command `/reset` that forces the session registered for the `(chat_id, thread_id)` where the command was issued to close (if open) and open a new session with a fresh briefing. Messages that look like this command MUST be handled on the deterministic command path and MUST NOT be forwarded to that session as a normal user prompt. When the session registered for that `(chat_id, thread_id)` is currently processing a turn (has an in-flight `prompt()` call), the system SHALL cancel that turn and wait for it to release its lock before closing the session, rather than closing the underlying connection while the turn is still in flight. The new session SHALL retain the `(chat_id, thread_id)`'s previously bound `project_id` and `agent`, if any were previously recorded for that key — `/reset` SHALL NOT reset either binding to the brain's defaults. When `/reset` is issued for the main chat (`thread_id` absent / NULL) and a live in-memory session exists for that key, the system SHALL attempt the main-chat continuation-summary turn defined by `session-reset-summary` before closing that live session.

#### Scenario: Reset closes and reopens the session for the current chat/thread

- **WHEN** the allowed user sends `/reset` in an allowed chat
- **THEN** telebrain closes the session registered for that `(chat_id, thread_id)` if one exists, opens a new session for the same key, sends the briefing to that new session, and replies to the user with a confirmation that the session was reloaded

##### Example: reset after an existing session

- **GIVEN** the session registered for `(chat_id, thread_id)` has id `old-1` and is already open
- **WHEN** the user sends `/reset` in that chat/thread
- **THEN** session `old-1` is closed, a different session id is opened for the same `(chat_id, thread_id)`, and the user-visible reply indicates success

#### Scenario: Reset works when no session is open yet

- **WHEN** the user sends `/reset` while no session is registered for that `(chat_id, thread_id)`
- **THEN** telebrain opens a new session for that key with briefing and replies with a success confirmation

#### Scenario: Reset is not forwarded to the session as a prompt

- **WHEN** the user sends `/reset`
- **THEN** the command path handles it and the reset target session's prompt handler is not invoked for that message

#### Scenario: Bot-suffixed command form is accepted

- **WHEN** the user sends `/reset@SomeBot` in a group
- **THEN** telebrain treats it as `/reset` and performs the same reload behavior, scoped to the `(chat_id, thread_id)` the command was sent in

#### Scenario: Reset cancels a turn that is still in flight

- **WHEN** the allowed user sends `/reset` for a `(chat_id, thread_id)` whose session currently has an in-flight `prompt()` call
- **THEN** the system calls `cancel()` on that session before closing it
- **AND** the in-flight call completes (releasing its lock) before the session is closed
- **AND** no error message from the cancelled turn is sent after the reload confirmation

#### Scenario: A cancelled turn does not leave a stray error after reload

- **WHEN** a turn is cancelled as part of a `/reset` triggered while it was in flight
- **THEN** the cancelled turn's own completion (whatever reply or fallback it produces) is handled entirely before `/reset`'s reload confirmation is sent
- **AND** the user does not receive an out-of-order error message referencing the cancelled turn after the new session has already started

#### Scenario: Reset preserves a project-scoped thread's binding

- **WHEN** the allowed user sends `/reset` in a `/task`-opened topic whose `sessions` row has a non-`NULL` `project_id`
- **THEN** the newly opened session uses that same project's `path` as its `cwd`
- **AND** the `sessions` row for that `(chat_id, thread_id)` after reload still has the same `project_id`

#### Scenario: Reset preserves a thread's non-default agent binding

- **WHEN** the allowed user sends `/reset` for a `(chat_id, thread_id)` whose `sessions` row has `agent` set to a non-default, still-`enabled` agent
- **THEN** the newly opened session uses that same agent's backend, model, and effort
- **AND** the `sessions` row for that `(chat_id, thread_id)` after reload still has the same `agent`

#### Scenario: Main-chat reset attempts continuation summary before close

- **WHEN** the allowed user sends `/reset` in the main chat while a live session exists for that key
- **THEN** telebrain attempts the continuation-summary turn for that live session before closing it
- **AND** the user-visible reload confirmation does not depend on summary success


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
### Requirement: Help lists the reset command

The command usage text returned for `/help` and `/start` SHALL include `/reset` and a short description that it reloads the session for the current chat/thread (for example after project permission changes).

#### Scenario: Help mentions reset

- **WHEN** the user sends `/help`
- **THEN** the reply includes `/reset` and indicates it reloads the session for the current chat/thread

<!-- @trace
source: thread-scoped-reply-channel
updated: 2026-08-05
code:
  - src/telebrain/brain.py
  - src/telebrain/commands.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/sessions.py
  - README.md
  - src/telebrain/chat/base.py
  - src/telebrain/executor.py
  - src/telebrain/mcp/server.py
  - uv.lock
  - src/telebrain/mcp/relay.py
  - src/telebrain/__main__.py
  - src/telebrain/chat/telegram.py
tests:
  - tests/test_executor.py
  - tests/test_sessions.py
  - tests/test_mcp_tools.py
  - tests/test_reply_relay.py
  - tests/test_brain.py
  - tests/test_telegram.py
  - tests/test_chat_adapter.py
  - tests/test_commands.py
-->