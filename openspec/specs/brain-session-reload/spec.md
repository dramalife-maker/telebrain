# brain-session-reload Specification

## Purpose

TBD - created by archiving change 'reload-session-after-permission-change'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/brain.rs`（`reload_session`）、`src/commands.rs`
（`take_reset`／`/reset` 的用法說明）。

## Requirements

### Requirement: User can force-reload the brain session via slash command

The system SHALL expose a Telegram slash command `/reset` that forces the session registered for the `(chat_id, thread_id)` where the command was issued to close (if open) and open a new session with a fresh briefing. Messages that look like this command MUST be handled on the deterministic command path and MUST NOT be forwarded to that session as a normal user prompt. When the session registered for that `(chat_id, thread_id)` is currently processing a turn (has an in-flight `prompt()` call), the system SHALL cancel that turn and wait for it to release its lock before closing the session, rather than closing the underlying connection while the turn is still in flight. The new session SHALL retain the `(chat_id, thread_id)`'s previously bound `project_id` and `agent`, if any were previously recorded for that key — `/reset` SHALL NOT reset either binding to the brain's defaults. When `/reset` is issued for a main-chat key (operator home classification from `configurable-home-thread`) and a live in-memory session exists for that key, the system SHALL attempt the main-chat continuation-summary turn defined by `session-reset-summary` before closing that live session.

#### Scenario: Reset closes and reopens the session for the current chat/thread

- **WHEN** the allowed user sends `/reset` in an allowed chat
- **THEN** telebrain closes the session registered for that `(chat_id, thread_id)` if one exists, opens a new session for the same key, sends the briefing to that new session, and replies to the user with a confirmation that the session was reloaded

#### Scenario: Main-chat reset attempts continuation summary before close

- **WHEN** the allowed user sends `/reset` in a main-chat key while a live session exists for that key
- **THEN** telebrain attempts the continuation-summary turn for that live session before closing it
- **AND** the user-visible reload confirmation does not depend on summary success

#### Scenario: Configured home reset summarizes; General on group_id does not

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **WHEN** the allowed user sends `/reset` in `(G, "42")` with a live session
- **THEN** telebrain attempts the continuation-summary turn before close
- **WHEN** the allowed user sends `/reset` in `(G, None)` with a live session
- **THEN** telebrain does not attempt the main-chat continuation-summary turn for that key


<!-- @trace
source: configurable-home-thread
updated: 2026-08-09
code:
  - src/brain.rs
  - src/main.rs
  - README.md
  - config.example.yaml
  - src/config.rs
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

---
### Requirement: Interactive brain reopens the session after a prompt timeout

When an interactive brain prompt turn for a registered `(chat_id, thread_id)` fails with an agent prompt-execution timeout, the system SHALL, after presenting the timeout error on that turn's reply path, close the timed-out session for that key and open a new session for the same key using the same binding and briefing rules as a normal session open for that key. The system SHALL NOT require a process restart and SHALL NOT require the user to issue `/reset` before the next ordinary user message on that key can use a live session. The system SHALL NOT attempt the continuation-summary turn on this timeout-recovery path. Manual `/reset` behavior SHALL remain unchanged.

#### Scenario: Timeout recovery leaves a usable session without restart

- **WHEN** an interactive brain prompt for a `(chat_id, thread_id)` fails with a prompt-execution timeout
- **AND** the timeout error reply for that turn has been handled
- **THEN** the timed-out session for that key is no longer the live registered session
- **AND** a new session for the same key is opened (or the next ordinary ensure path can open one) without restarting the telebrain process
- **AND** a subsequent ordinary user message on that key does not depend on `/reset` to obtain a live session

#### Scenario: Timeout recovery skips continuation summary

- **WHEN** interactive brain timeout recovery closes a timed-out session for any key
- **THEN** the system does not attempt the continuation-summary turn as part of that recovery close

<!-- @trace
source: acp-idle-timeout-session-recover
updated: 2026-10-02
code:
  - src/agents/acp.rs
  - src/agents/base.rs
  - src/brain.rs
  - src/followup.rs
  - src/scheduler.rs
-->
