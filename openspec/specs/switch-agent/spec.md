# switch-agent Specification

## Purpose

TBD - created by archiving change 'switch-agent-command'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/brain.rs`（`switch_agent`，保留 project 綁定、
強制重建底層 session）、`src/commands.rs`（`take_agent`／`/agent` 用法說明）。

## Requirements

### Requirement: /agent switches the current chat or topic session to a named enabled agent

The system SHALL accept `/agent <name>` as a deterministic command (not sent to the brain conversation). When `<name>` matches a key in `config.agents` that is `enabled: true`, the system SHALL rebuild the ACP session for the current `(chat_id, thread_id)` — including ordinary conversation where `thread_id` is null — using that agent's backend, `model`, and `effort`. The system SHALL persist `<name>` in the `sessions.agent` column for that key. The system SHALL NOT open a new Telegram topic as part of this command.

#### Scenario: Switch agent inside an existing task topic

- **WHEN** a user sends `/agent cursor` inside a topic that already has a session, and `cursor` is `enabled: true`
- **THEN** the session for that `(chat_id, thread_id)` is closed and a new session is opened with the `cursor` backend, model, and effort
- **AND** the `sessions` row for that key has `agent` set to `"cursor"`
- **AND** no new topic is created

#### Scenario: Switch agent in ordinary conversation

- **WHEN** a user sends `/agent cursor` in ordinary conversation (`thread_id` null) and `cursor` is `enabled: true`
- **THEN** the ordinary-conversation session for that `chat_id` is rebuilt using the `cursor` backend, model, and effort
- **AND** `sessions.agent` for `(chat_id, thread_id=null)` is `"cursor"`


<!-- @trace
source: switch-agent-command
updated: 2026-08-06
code:
  - src/telebrain/__main__.py
  - src/telebrain/commands.py
  - src/telebrain/brain.py
tests:
  - tests/test_commands.py
  - tests/test_brain.py
-->

---
### Requirement: Switching agent preserves the project binding

When `/agent <name>` succeeds for a `(chat_id, thread_id)` whose `sessions` row has a non-null `project_id`, the system SHALL keep that `project_id` unchanged across the rebuild so subsequent turns continue to use the same project path and writable gating. The system SHALL NOT delete the `sessions` row as part of a successful agent switch.

#### Scenario: Topic with a project keeps project_id after switch

- **WHEN** a topic session has `project_id` set to an enabled project and the user sends `/agent cursor` with a valid enabled agent
- **THEN** after the switch the `sessions` row still has the same `project_id`
- **AND** the reopened session uses that project's path as `cwd`


<!-- @trace
source: switch-agent-command
updated: 2026-08-06
code:
  - src/telebrain/__main__.py
  - src/telebrain/commands.py
  - src/telebrain/brain.py
tests:
  - tests/test_commands.py
  - tests/test_brain.py
-->

---
### Requirement: Invalid or missing /agent name is rejected without mutating the session

When `/agent` is missing `<name>`, or `<name>` is not an `enabled: true` key in `config.agents`, the system SHALL reply with a usage message listing currently available agent names, SHALL NOT close the live session, and SHALL NOT change `sessions.agent` or `project_id`.

#### Scenario: Unknown agent name

- **WHEN** a user sends `/agent not-a-real-agent`
- **THEN** the user receives a usage reply listing available agent names
- **AND** the live session (if any) remains open
- **AND** no `sessions` row is updated for agent

#### Scenario: Missing agent name

- **WHEN** a user sends `/agent` with no name token
- **THEN** the user receives a usage reply listing available agent names
- **AND** no session rebuild occurs

#### Scenario: Unknown agent name does not summarize

- **WHEN** a user sends `/agent not-a-real-agent` while a live session exists for that key
- **THEN** telebrain does not perform a continuation-summary turn
- **AND** the live session remains open


<!-- @trace
source: agent-switch-summary
updated: 2026-09-15
code:
  - src/brain.rs
  - src/chat/telegram.rs
  - src/telegram_user/receive.rs
  - src/telegram_user/mod.rs
  - CLAUDE.md
  - README.md
-->

---
### Requirement: Successful /agent summarizes the live session then injects the stored summary

When `/agent <name>` succeeds for the current `(chat_id, thread_id)`, the system SHALL attempt the continuation-summary turn defined by `session-reset-summary` for that key before closing the live session if one exists, SHALL persist a non-empty result in `sessions.summary`, SHALL rebuild the ACP session as already required, and SHALL inject a non-empty stored summary into the new session. This SHALL apply to both main-chat keys and topic keys. The user-visible success reply SHALL NOT depend on summary success. The system SHALL NOT announce summarization as a separate Telegram message.

#### Scenario: Topic agent switch summarizes then injects

- **WHEN** a user sends `/agent cursor` inside a topic that already has a live session, and `cursor` is enabled
- **THEN** telebrain prompts that live session for a continuation summary before closing it
- **AND** a non-empty summary result is stored in `sessions.summary` for that `(chat_id, thread_id)`
- **AND** the rebuilt session receives that summary as a silent prompt after system prompts
- **AND** the user-visible reply is the existing switch-success message

#### Scenario: Main-chat agent switch summarizes then injects after briefing

- **WHEN** a user sends `/agent cursor` in a main-chat key that has a live session, and `cursor` is enabled
- **THEN** telebrain prompts that live session for a continuation summary before closing it
- **AND** the rebuilt session receives that summary as a silent prompt after system prompts, briefing, and long-term memory injection

#### Scenario: No live slot still switches

- **WHEN** a user sends `/agent cursor` for a key with no live in-memory session, and `cursor` is enabled
- **THEN** telebrain does not perform a continuation-summary turn
- **AND** a new session is still opened with the `cursor` backend
- **AND** a non-empty stored `sessions.summary` for that key is still injected

<!-- @trace
source: agent-switch-summary
updated: 2026-09-15
code:
  - src/brain.rs
  - src/chat/telegram.rs
  - src/telegram_user/receive.rs
  - src/telegram_user/mod.rs
  - CLAUDE.md
  - README.md
-->