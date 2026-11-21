# task-project-routing Specification

## Purpose

TBD - created by archiving change 'task-project-routing'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/brain.rs`（`extract_task`：PLAN mode 抽取專案與
濃縮標題、`open_thread_session`）、`src/main.rs`（`open_task_topic`：開 topic、登記
session、背景自動執行原句）、`src/commands.rs`（`take_task`／`--agent` flag 解析）。

## Requirements

### Requirement: /task extracts a matching project and a condensed title from free text

When `/task <description>` is received with a non-empty `description` — the text following `/task`, with any leading `--agent <name>` flag already removed — the system SHALL open a one-shot session in `SessionMode.PLAN` on the brain's default backend, without registering it in the session registry, to extract a candidate project reference and a condensed topic title from `description`. The extraction prompt SHALL include the current `name`, `description`, and `aliases` of every `enabled` row in the `projects` table. The system SHALL close the one-shot session after extraction completes. The extraction step SHALL always use the brain's default backend, regardless of any `--agent` flag on the `/task` command.

#### Scenario: Description references a registered project by name

- **WHEN** a user sends `/task 到 crm-tool 專案中，執行 crm 更新流程` and a project named `crm-tool` is registered and enabled
- **THEN** the extraction resolves to that project and a condensed title (not the raw description truncated at 128 characters)

#### Scenario: Description does not reference any registered project

- **WHEN** a user sends `/task 幫我看一下今天的行程` and no registered project name or alias appears in the text
- **THEN** the extraction resolves to no project, with a condensed title derived from the description

#### Scenario: Extraction input excludes the --agent flag

- **WHEN** a user sends `/task --agent cursor 到 crm-tool 專案中，執行 crm 更新流程`
- **THEN** the text passed to extraction is `到 crm-tool 專案中，執行 crm 更新流程`, not the raw command text including `--agent cursor`
- **AND** the extraction session itself still runs on the brain's default backend, not `cursor`


<!-- @trace
source: task-agent-flag
updated: 2026-08-06
code:
  - src/telebrain/commands.py
  - src/telebrain/brain.py
  - src/telebrain/__main__.py
tests:
  - tests/test_main.py
  - tests/test_commands.py
  - tests/test_brain.py
-->

---
### Requirement: Unmatched or failed extraction falls back to pre-existing /task behavior

The system SHALL treat the following outcomes identically, as "no project matched": the extraction session fails to open, `prompt()` times out or raises, the extraction reply cannot be parsed as the expected structure, the parsed project field is empty, or the parsed project name does not correspond to any `enabled` row in `projects` via `Store.find_project()`. In every such case the system SHALL proceed exactly as `/task` behaved before this change: the topic cwd SHALL be the brain's fixed working directory, the persisted `project_id` SHALL be `NULL`, and the topic title SHALL fall back to the description truncated to 128 characters. The system SHALL NOT send the user any error or warning message for these cases; the system SHALL log the fallback.

#### Scenario: Extraction call raises an exception

- **WHEN** the one-shot extraction session raises an exception during `open_session()` or `prompt()`
- **THEN** `/task` still opens a new topic
- **AND** the new session's cwd is the brain's fixed working directory
- **AND** no project_id is persisted for that session
- **AND** the user receives no message stating that extraction failed

#### Scenario: Extraction names a project that does not exist

- **WHEN** the extraction reply names a project that `Store.find_project()` cannot find among enabled projects
- **THEN** the system proceeds as if no project had been matched

#### Scenario: Empty /task description skips extraction

- **WHEN** a user sends `/task` with no description
- **THEN** the system does not invoke the extraction session
- **AND** proceeds with no project matched, using the existing default title


<!-- @trace
source: task-project-routing
updated: 2026-08-06
code:
  - src/telebrain/sessions.py
  - src/telebrain/__main__.py
  - src/telebrain/db/store.py
  - src/telebrain/brain.py
tests:
  - tests/test_brain.py
  - tests/test_commands.py
-->

---
### Requirement: A matched project determines the new session's working directory and is persisted

When `/task` resolves to a matched project, the system SHALL open the new topic's session with `cwd` set to that project's `path`, and SHALL persist that project's `id` as the `project_id` of the `sessions` row for that `(chat_id, thread_id)`.

#### Scenario: New session opens in the matched project's path

- **WHEN** `/task` resolves to project `crm-tool` whose `path` is `/srv/crm-tool`
- **THEN** the new topic's session is opened with `cwd=/srv/crm-tool`
- **AND** the `sessions` row for that `(chat_id, thread_id)` has `project_id` set to `crm-tool`'s id


<!-- @trace
source: task-project-routing
updated: 2026-08-06
code:
  - src/telebrain/sessions.py
  - src/telebrain/__main__.py
  - src/telebrain/db/store.py
  - src/telebrain/brain.py
tests:
  - tests/test_brain.py
  - tests/test_commands.py
-->

---
### Requirement: Resuming a project-scoped thread session re-derives cwd from the persisted project_id

When a `(chat_id, thread_id)` session is resumed and its `sessions` row has a non-`NULL` `project_id`, the system SHALL look up that project and use its `path` as the `cwd` passed to `resume_session()`, even when the caller triggering the resume did not itself supply a project (e.g. a follow-up message inside an already-open topic). If the looked-up project cannot be found (removed or disabled), the system SHALL fall back to the brain's fixed working directory and SHALL NOT block or error the triggering message.

#### Scenario: A follow-up message in a project-scoped topic resumes with the correct cwd

- **WHEN** a message arrives for a `(chat_id, thread_id)` whose `sessions` row has `project_id` set to a still-enabled project, and no live in-memory session exists
- **THEN** `resume_session()` is called with `cwd` set to that project's current `path`

#### Scenario: The persisted project was removed before resume

- **WHEN** a message arrives for a `(chat_id, thread_id)` whose `sessions` row references a `project_id` that no longer resolves via `Store.get_project()`
- **THEN** the system resumes the session with `cwd` set to the brain's fixed working directory
- **AND** the triggering message is still processed without an error reply


<!-- @trace
source: task-project-routing
updated: 2026-08-06
code:
  - src/telebrain/sessions.py
  - src/telebrain/__main__.py
  - src/telebrain/db/store.py
  - src/telebrain/brain.py
tests:
  - tests/test_brain.py
  - tests/test_commands.py
-->

---
### Requirement: Non-whitelisted actions on a project-scoped thread are gated by the project's writable flag

For a session whose `(chat_id, thread_id)` has a known, non-`NULL` project, the system SHALL evaluate permission requests that are not in the MCP allowed-titles whitelist using `permissions.decide()` with `Context(trigger=Trigger.CHAT, writable=<project.writable>, is_self=False, in_scope=True)`. `Decision.ALLOW` SHALL permit the action; `Decision.DENY` SHALL deny it and SHALL record an `audit_log` entry. For a session with no known project (including ordinary, non-`/task` conversation), permission evaluation SHALL be unchanged from before this change.

#### Scenario: Read action on a read-only project is allowed

- **WHEN** a project-scoped session for a project with `writable=0` requests a `read` action that is not in the MCP whitelist
- **THEN** the action is allowed

#### Scenario: Write action on a read-only project is denied

- **WHEN** a project-scoped session for a project with `writable=0` requests a `write` action that is not in the MCP whitelist
- **THEN** the action is denied
- **AND** an `audit_log` entry is recorded

#### Scenario: Execute action on a read-only project is allowed

- **WHEN** a project-scoped session for a project with `writable=0` requests an `execute` action that is not in the MCP whitelist
- **THEN** the action is allowed

#### Scenario: Write or execute action on a writable project is allowed

- **WHEN** a project-scoped session for a project with `writable=1` requests a `write` or `execute` action that is not in the MCP whitelist
- **THEN** the action is allowed

#### Scenario: MCP-whitelisted actions bypass project gating

- **WHEN** a project-scoped session requests an action whose title is in the MCP allowed-titles whitelist
- **THEN** the action is allowed, independent of the project's `writable` flag


<!-- @trace
source: remove-permission-bypass-toggle
updated: 2026-08-27
code:
  - src/brain.rs
  - src/agents/profiles/claude_code.rs
  - src/agents/profile.rs
  - src/settings/page.html
  - src/db/settings.rs
  - README.md
  - src/agents/profiles/cursor.rs
  - src/placeholder_status.rs
  - src/agents/acp.rs
  - src/scheduler.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/commands.rs
  - examples/acp_smoke.rs
  - config.example.yaml
  - src/agents/base.rs
  - src/agents/profiles/kiro.rs
  - src/agents/profiles/codex.rs
  - src/db/store.rs
  - src/permissions.rs
  - src/main.rs
  - src/db/schema.sql
-->

---
### Requirement: /task auto-executes the original description in the newly opened session

After the new topic's session is opened (with or without a matched project, and using whichever agent was selected via `--agent` or the brain's default), the system SHALL send the full, unmodified `description` — the text following `/task`, with any leading `--agent <name>` flag already removed — as the first prompt to that session, following the same placeholder-message, streamed-reply-collection, timeout, and error-handling flow used for ordinary conversation turns. The reply the issuing chat receives from the `/task` command itself SHALL only confirm that a new topic was opened (including the new thread id and selected agent) and SHALL NOT claim the chat must be a group; it SHALL NOT wait for the task execution to complete. The execution result SHALL appear as an edited reply inside the new topic.

#### Scenario: Issuer receives a short confirmation while work continues in the topic

- **WHEN** `/task` opens a topic and starts executing the description
- **THEN** the issuing chat receives a short confirmation that the topic was opened
- **AND** the confirmation does not wait for the topic execution to finish

#### Scenario: Confirmation works for private chat /task

- **WHEN** `/task` successfully opens a topic in a private chat
- **THEN** the user receives a confirmation naming the new thread id
- **AND** the confirmation does not say the topic was opened only in a group


<!-- @trace
source: private-chat-task-topics
updated: 2026-08-09
code:
  - README.md
  - src/main.rs
  - src/chat/telegram.rs
  - src/brain.rs
  - scripts/spike_private_chat_topics.ps1
  - config.example.yaml
  - src/commands.rs
-->

---
### Requirement: /task can select which agent executes the new topic's session

`/task` SHALL accept an optional `--agent <name>` flag positioned immediately after `/task` and before the task description. When `<name>` matches a key in `config.agents` that is `enabled: true`, the system SHALL open the new topic's session using that agent's backend, and SHALL use that agent's own `model` and `effort` (from `config.agents.<name>`) instead of `BrainConfig.model`/`BrainConfig.effort`. The system SHALL persist `<name>` as the `agent` column of the `sessions` row for that `(chat_id, thread_id)`. When `/task` is sent without `--agent`, the system SHALL use the brain's default agent (`BrainConfig.agent`), unchanged from prior behavior.

#### Scenario: A valid --agent selects the backend, model, and effort for the new session

- **WHEN** a user sends `/task --agent cursor 到 crm-tool 專案中，執行 crm 更新流程` and `cursor` is an `enabled: true` key in `config.agents`
- **THEN** the new topic's session is opened using the `cursor` backend, with `model` and `effort` taken from `config.agents.cursor`
- **AND** the `sessions` row for that `(chat_id, thread_id)` has `agent` set to `"cursor"`

#### Scenario: No --agent flag uses the brain's default agent

- **WHEN** a user sends `/task 到 crm-tool 專案中，執行 crm 更新流程` with no `--agent` flag
- **THEN** the new topic's session is opened using the brain's default agent, backend, model, and effort — unchanged from behavior before this requirement


<!-- @trace
source: task-agent-flag
updated: 2026-08-06
code:
  - src/telebrain/commands.py
  - src/telebrain/brain.py
  - src/telebrain/__main__.py
tests:
  - tests/test_main.py
  - tests/test_commands.py
  - tests/test_brain.py
-->

---
### Requirement: An invalid or disabled --agent name is rejected without opening a topic

When `/task --agent <name> ...` is received and `<name>` does not match any key in `config.agents`, or matches a key whose `enabled` is `false`, the system SHALL NOT open a new topic, SHALL NOT invoke project extraction or task execution, and SHALL reply with a usage message listing the currently available agent names. This determination SHALL be made entirely on the deterministic command-parsing path, without involving the brain.

#### Scenario: Unknown agent name is rejected

- **WHEN** a user sends `/task --agent not-a-real-agent 到 crm-tool 專案中，執行 crm 更新流程`
- **THEN** no new topic is opened
- **AND** the user receives a usage reply listing the currently available agent names
- **AND** no project extraction or task execution occurs

#### Scenario: Disabled agent name is rejected

- **WHEN** a user sends `/task --agent <name> <description>` and `<name>` exists in `config.agents` with `enabled: false`
- **THEN** the request is rejected the same way as an unknown agent name


<!-- @trace
source: task-agent-flag
updated: 2026-08-06
code:
  - src/telebrain/commands.py
  - src/telebrain/brain.py
  - src/telebrain/__main__.py
tests:
  - tests/test_main.py
  - tests/test_commands.py
  - tests/test_brain.py
-->

---
### Requirement: Resuming an agent-scoped thread session re-derives backend and model/effort from the persisted agent

When a `(chat_id, thread_id)` session is resumed and its `sessions` row has a non-default `agent` value that still matches an `enabled: true` key in `config.agents`, the system SHALL use that agent's backend, `model`, and `effort` for the `resume_session()` call, even when the caller triggering the resume did not itself specify an agent.

#### Scenario: A follow-up message in an agent-scoped topic resumes with the correct agent

- **WHEN** a message arrives for a `(chat_id, thread_id)` whose `sessions` row has `agent` set to `"cursor"`, `cursor` is still `enabled: true`, and no live in-memory session exists
- **THEN** `resume_session()` is called using the `cursor` backend, with `model` and `effort` from `config.agents.cursor`


<!-- @trace
source: task-agent-flag
updated: 2026-08-06
code:
  - src/telebrain/commands.py
  - src/telebrain/brain.py
  - src/telebrain/__main__.py
tests:
  - tests/test_main.py
  - tests/test_commands.py
  - tests/test_brain.py
-->

---
### Requirement: An agent removed or disabled before resume falls back to the brain's default agent

When a `(chat_id, thread_id)` session is resumed and its `sessions` row references an `agent` value that no longer exists in the configured agents, the system SHALL fall back to the brain's default agent, backend, model, and effort for that resume, and SHALL NOT block or error the triggering message. When the referenced agent still exists but is disabled, the system SHALL reply with an error naming that agent as disabled and SHALL NOT open or resume a session for the triggering message.

#### Scenario: The persisted agent was removed before resume

- **WHEN** a message arrives for a `(chat_id, thread_id)` whose `sessions` row references an `agent` that no longer exists in the configured agents
- **THEN** the system resumes the session using the brain's default agent, backend, model, and effort
- **AND** the triggering message is still processed without an error reply

#### Scenario: The persisted agent was disabled before resume

- **WHEN** a message arrives for a `(chat_id, thread_id)` whose `sessions` row references agent `a2`, which exists but is disabled
- **THEN** the system replies with an error stating that agent `a2` is disabled
- **AND** no session is opened or resumed for that message
