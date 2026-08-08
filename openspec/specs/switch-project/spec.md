# switch-project Specification

## Purpose

TBD - created by archiving change 'switch-project'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/brain.rs`（`switch_project`，保留 agent 綁定、
`none` 清除專案、重建 session 後依序送兩層 system prompt）、`src/commands.rs`
（`take_project_switch`／`/project switch` 用法說明）。

## Requirements

### Requirement: /project switch rebinds the current chat or topic session to a named enabled project

The system SHALL accept `/project switch <name>` as a deterministic command (not sent to the brain conversation). When `<name>` (case-insensitive) matches an `enabled` row in the `projects` table, the system SHALL rebuild the ACP session for the current `(chat_id, thread_id)` — including ordinary conversation where `thread_id` is null — using that project's `path` as `cwd` and that project's `writable` flag for permission gating. The system SHALL persist the matched project's id in the `sessions.project_id` column for that key. The system SHALL NOT open a new Telegram topic as part of this command.

#### Scenario: Switch project inside a manually created topic

- **WHEN** an admin sends `/project switch crm-tool` inside a topic that was not opened by `/task` and has no existing session, and `crm-tool` is a registered, enabled project
- **THEN** a new session is opened for that `(chat_id, thread_id)` using `crm-tool`'s `path` as `cwd`
- **AND** the `sessions` row for that key has `project_id` set to `crm-tool`'s id

#### Scenario: Switch project inside an existing task topic

- **WHEN** an admin sends `/project switch other-tool` inside a `/task` topic whose session is already bound to a different project
- **THEN** the session for that `(chat_id, thread_id)` is closed and a new session is opened using `other-tool`'s `path` as `cwd`
- **AND** the `sessions` row for that key has `project_id` set to `other-tool`'s id
- **AND** no new topic is created

#### Scenario: Switch project in ordinary conversation

- **WHEN** an admin sends `/project switch crm-tool` in ordinary conversation (`thread_id` null) and `crm-tool` is enabled
- **THEN** the ordinary-conversation session for that `chat_id` is rebuilt using `crm-tool`'s `path` as `cwd`
- **AND** `sessions.project_id` for `(chat_id, thread_id=null)` is set to `crm-tool`'s id


<!-- @trace
source: switch-project
updated: 2026-08-06
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/config.py
  - src/telebrain/commands.py
  - uv.lock
  - src/telebrain/__main__.py
tests:
  - tests/test_config.py
  - tests/test_commands.py
  - tests/test_brain.py
  - tests/test_main.py
  - tests/test_notion_reporter_config.py
-->

---
### Requirement: /project switch none clears the project binding

`/project switch none` (case-insensitive) SHALL rebuild the session for the current `(chat_id, thread_id)` with no associated project — `cwd` set to the brain's fixed working directory and `sessions.project_id` set to `NULL`. `none` SHALL be treated as this clearing sentinel even if a project literally named `none` were ever registered.

#### Scenario: Clearing an existing project binding

- **WHEN** an admin sends `/project switch none` for a `(chat_id, thread_id)` whose `sessions` row currently has a non-null `project_id`
- **THEN** the session is rebuilt with `cwd` set to the brain's fixed working directory
- **AND** the `sessions` row for that key has `project_id` set to `NULL`


<!-- @trace
source: switch-project
updated: 2026-08-06
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/config.py
  - src/telebrain/commands.py
  - uv.lock
  - src/telebrain/__main__.py
tests:
  - tests/test_config.py
  - tests/test_commands.py
  - tests/test_brain.py
  - tests/test_main.py
  - tests/test_notion_reporter_config.py
-->

---
### Requirement: Switching project preserves the agent binding

When `/project switch <name>` (including `none`) succeeds for a `(chat_id, thread_id)` whose `sessions` row has a non-default `agent`, the system SHALL keep that `agent` unchanged across the rebuild, using the same backend, model, and effort as before the switch. The system SHALL NOT delete the `sessions` row as part of a successful project switch.

#### Scenario: Topic with a non-default agent keeps its agent after switch

- **WHEN** a topic session has `agent` set to a non-default, still-enabled agent and an admin sends `/project switch other-tool` with a valid enabled project
- **THEN** after the switch the `sessions` row still has the same `agent`
- **AND** the reopened session uses that agent's backend, model, and effort


<!-- @trace
source: switch-project
updated: 2026-08-06
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/config.py
  - src/telebrain/commands.py
  - uv.lock
  - src/telebrain/__main__.py
tests:
  - tests/test_config.py
  - tests/test_commands.py
  - tests/test_brain.py
  - tests/test_main.py
  - tests/test_notion_reporter_config.py
-->

---
### Requirement: Invalid or missing /project switch name is rejected without mutating the session

When `/project switch` is missing `<name>`, or `<name>` is neither `none` nor an `enabled` project in the `projects` table, the system SHALL reply with a usage message listing currently available project names, SHALL NOT close the live session, and SHALL NOT change `sessions.project_id` or `agent`. This determination SHALL be made entirely on the deterministic command-parsing path, without involving the brain.

#### Scenario: Unknown project name

- **WHEN** an admin sends `/project switch not-a-real-project`
- **THEN** the user receives a usage reply listing available project names
- **AND** the live session (if any) remains open
- **AND** no `sessions` row is updated for `project_id`

#### Scenario: Missing project name

- **WHEN** an admin sends `/project switch` with no name token
- **THEN** the user receives a usage reply listing available project names
- **AND** no session rebuild occurs


<!-- @trace
source: switch-project
updated: 2026-08-06
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/config.py
  - src/telebrain/commands.py
  - uv.lock
  - src/telebrain/__main__.py
tests:
  - tests/test_config.py
  - tests/test_commands.py
  - tests/test_brain.py
  - tests/test_main.py
  - tests/test_notion_reporter_config.py
-->

---
### Requirement: A rebuilt session receives both system prompt layers

When `/project switch <name>` (including `none`) rebuilds a session, the system SHALL send the resulting session the same system-prompt injection sequence used for any freshly created session: the new project's `system_prompt` (if `<name>` is not `none` and that project has one), followed by the thread's own `sessions.system_prompt` (if set), each as a separate standalone `prompt()` turn whose response is not relayed to the user.

#### Scenario: New project's default system prompt is sent after switching

- **WHEN** `/project switch crm-tool` succeeds and `crm-tool` has `system_prompt` set to `這個專案是 CRM 工具`
- **THEN** the rebuilt session receives a `prompt()` turn with `這個專案是 CRM 工具`

#### Scenario: The thread's own system prompt is still sent after switching projects

- **WHEN** `/project switch other-tool` succeeds for a thread whose `sessions.system_prompt` is already set to `S`
- **THEN** the rebuilt session receives a `prompt()` turn with `S`, in addition to any new project default

<!-- @trace
source: switch-project
updated: 2026-08-06
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/config.py
  - src/telebrain/commands.py
  - uv.lock
  - src/telebrain/__main__.py
tests:
  - tests/test_config.py
  - tests/test_commands.py
  - tests/test_brain.py
  - tests/test_main.py
  - tests/test_notion_reporter_config.py
-->