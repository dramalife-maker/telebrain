# session-system-prompt Specification

## Purpose

TBD - created by archiving change 'session-system-prompt'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/brain.rs`（`set_system_prompt`／
`send_system_prompts`，專案層跟 thread 層依序送出）、`src/commands.rs`（`/system`
指令）、`src/db/store.rs`（`projects.system_prompt`／`sessions.system_prompt` 欄位）。

## Requirements

### Requirement: A project can have a default system prompt

`/project system <name> <text>` SHALL set the `system_prompt` column of the `projects` row identified by `<name>` (case-insensitive) to `<text>`. When `<name>` does not match any registered project, the system SHALL reply with an error and SHALL NOT modify any row. When `<text>` is an empty string, the system SHALL clear the project's `system_prompt` (set it to `NULL`).

#### Scenario: Setting a project's default system prompt

- **WHEN** a user sends `/project system crm-tool 這個專案是 CRM 工具，改動前先看 CHANGELOG.md`
- **THEN** the `crm-tool` project's `system_prompt` column is set to that text
- **AND** the user receives a confirmation reply

#### Scenario: Clearing a project's default system prompt

- **WHEN** a user sends `/project system crm-tool ""`
- **THEN** the `crm-tool` project's `system_prompt` column is set to `NULL`

#### Scenario: Unknown project name is rejected

- **WHEN** a user sends `/project system not-a-real-project <text>`
- **THEN** the system replies with an error
- **AND** no `projects` row is modified


<!-- @trace
source: session-system-prompt
updated: 2026-08-06
code:
  - src/telebrain/db/userdata.py
  - src/telebrain/commands.py
  - uv.lock
  - src/telebrain/projects.py
  - src/telebrain/__main__.py
  - src/telebrain/db/schema.sql
  - src/telebrain/db/store.py
  - src/telebrain/brain.py
tests:
  - tests/test_sessions_store.py
  - tests/test_brain.py
  - tests/test_commands.py
  - tests/test_projects.py
-->

---
### Requirement: A thread can have its own system prompt, settable at any time

`/system <text>` SHALL set the `system_prompt` column of the `sessions` row for the `(chat_id, thread_id)` where the command was issued, overwriting any previously stored value for that row (not appending to it). When no `sessions` row exists yet for that `(chat_id, thread_id)`, the system SHALL first ensure a session exists for that key, using the same defaults as ordinary conversation (`cwd` is the brain's fixed working directory when the key has no associated project), before setting `system_prompt`. When `<text>` is empty, the system SHALL clear the thread's `system_prompt` (set it to `NULL`) and SHALL NOT send any prompt to the session. `/system` SHALL be usable for any `(chat_id, thread_id)` with a known or ensurable session, not only threads opened by `/task`.

#### Scenario: Setting a system prompt on an already-open /task topic

- **WHEN** a user sends `/system 這次先不要動 migration` inside an already-open `/task` topic
- **THEN** the `sessions` row for that `(chat_id, thread_id)` has `system_prompt` set to that text
- **AND** the user receives a confirmation reply

#### Scenario: Setting a system prompt in ordinary conversation with no prior session

- **WHEN** a user sends `/system <text>` in a chat/thread with no prior message and no existing `sessions` row
- **THEN** the system opens a new session for that `(chat_id, thread_id)` using ordinary-conversation defaults
- **AND** the `sessions` row's `system_prompt` is set to `<text>`

#### Scenario: A second /system call overwrites, not appends

- **WHEN** a user sends `/system A` and later sends `/system B` in the same `(chat_id, thread_id)`
- **THEN** the `sessions` row's `system_prompt` is `B`, not a concatenation of `A` and `B`

#### Scenario: Empty /system clears the stored value

- **WHEN** a user sends `/system` with no text, and the thread previously had a `system_prompt` set
- **THEN** the `sessions` row's `system_prompt` is set to `NULL`
- **AND** no prompt is sent to the session for this action


<!-- @trace
source: session-system-prompt
updated: 2026-08-06
code:
  - src/telebrain/db/userdata.py
  - src/telebrain/commands.py
  - uv.lock
  - src/telebrain/projects.py
  - src/telebrain/__main__.py
  - src/telebrain/db/schema.sql
  - src/telebrain/db/store.py
  - src/telebrain/brain.py
tests:
  - tests/test_sessions_store.py
  - tests/test_brain.py
  - tests/test_commands.py
  - tests/test_projects.py
-->

---
### Requirement: Setting a thread's system prompt immediately sends it to the live session

When `/system <text>` (non-empty) results in a live session for that `(chat_id, thread_id)`, the system SHALL send `<text>` as one additional, standalone `prompt()` turn to that session immediately after persisting it. The agent's response to that turn SHALL NOT be relayed to the user; the `/system` command's own reply is the only user-visible confirmation.

#### Scenario: The new system prompt is sent to the live session

- **WHEN** `/system 這次先不要動 migration` is sent for a thread with a live session
- **THEN** `這次先不要動 migration` is sent to that session as a `prompt()` call
- **AND** the agent's reply to that call does not appear in the chat


<!-- @trace
source: session-system-prompt
updated: 2026-08-06
code:
  - src/telebrain/db/userdata.py
  - src/telebrain/commands.py
  - uv.lock
  - src/telebrain/projects.py
  - src/telebrain/__main__.py
  - src/telebrain/db/schema.sql
  - src/telebrain/db/store.py
  - src/telebrain/brain.py
tests:
  - tests/test_sessions_store.py
  - tests/test_brain.py
  - tests/test_commands.py
  - tests/test_projects.py
-->

---
### Requirement: A freshly created underlying session receives both system prompt layers

Whenever the system creates a new underlying agent session for a `(chat_id, thread_id)` — whether because none existed, or because a resume attempt failed and a fresh session was opened instead, or because `/agent` rebuilt the session — the system SHALL send, as separate standalone `prompt()` turns and before any existing briefing, first the `system_prompt` of the session's associated project (if the session has a matched project and that project has a non-empty `system_prompt`), then the `system_prompt` persisted in that session's own `sessions` row (if non-empty). Neither layer replaces the other. When the underlying session is resumed successfully (not freshly created), the system SHALL NOT resend either layer, since the resumed session's history already contains them.

#### Scenario: A new /task topic bound to a project receives the project's default first

- **WHEN** `/task` opens a new topic bound to project `crm-tool`, whose `system_prompt` is `這個專案是 CRM 工具`, and the thread has no prior `sessions.system_prompt`
- **THEN** the new session receives one `prompt()` turn with `這個專案是 CRM 工具`
- **AND** no second system-prompt turn is sent (the thread has no `sessions.system_prompt` yet)

#### Scenario: Both layers are sent in order

- **WHEN** a fresh session is created for a `(chat_id, thread_id)` whose associated project has `system_prompt` set to `P`, and whose `sessions` row already has `system_prompt` set to `S`
- **THEN** the session receives a `prompt()` turn with `P`, followed by a `prompt()` turn with `S`

#### Scenario: Successful resume does not resend either layer

- **WHEN** a `(chat_id, thread_id)` session with both layers set is resumed successfully (not freshly created)
- **THEN** no system-prompt `prompt()` turns are sent for this resume

#### Scenario: Rebuilding a session via /agent also receives both layers

- **WHEN** `/agent <name>` rebuilds the session for a `(chat_id, thread_id)` that has both a matched project with `system_prompt` set and its own `sessions.system_prompt` set
- **THEN** the rebuilt session receives both layers as separate `prompt()` turns, in the same order as a fresh open

<!-- @trace
source: session-system-prompt
updated: 2026-08-06
code:
  - src/telebrain/db/userdata.py
  - src/telebrain/commands.py
  - uv.lock
  - src/telebrain/projects.py
  - src/telebrain/__main__.py
  - src/telebrain/db/schema.sql
  - src/telebrain/db/store.py
  - src/telebrain/brain.py
tests:
  - tests/test_sessions_store.py
  - tests/test_brain.py
  - tests/test_commands.py
  - tests/test_projects.py
-->