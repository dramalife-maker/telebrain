# task-project-routing Specification

## Purpose

TBD - created by archiving change 'task-project-routing'. Update Purpose after archive.

## Requirements

### Requirement: /task extracts a matching project and a condensed title from free text

When `/task <description>` is received with a non-empty description, the system SHALL open a one-shot session in `SessionMode.PLAN` on the brain's own backend, without registering it in the session registry, to extract a candidate project reference and a condensed topic title from `description`. The extraction prompt SHALL include the current `name`, `description`, and `aliases` of every `enabled` row in the `projects` table. The system SHALL close the one-shot session after extraction completes.

#### Scenario: Description references a registered project by name

- **WHEN** a user sends `/task 到 crm-tool 專案中，執行 crm 更新流程` and a project named `crm-tool` is registered and enabled
- **THEN** the extraction resolves to that project and a condensed title (not the raw description truncated at 128 characters)

#### Scenario: Description does not reference any registered project

- **WHEN** a user sends `/task 幫我看一下今天的行程` and no registered project name or alias appears in the text
- **THEN** the extraction resolves to no project, with a condensed title derived from the description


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

For a session whose `(chat_id, thread_id)` has a known, non-`NULL` project, the system SHALL evaluate permission requests that are not in the MCP allowed-titles whitelist using `permissions.decide()` with `Context(trigger=Trigger.CHAT, writable=<project.writable>, is_self=False, in_scope=True, bypass=<current global bypass flag>)`. `Decision.ALLOW` SHALL permit the action; any other decision (`Decision.ASK` or `Decision.DENY`) SHALL deny it and SHALL record an `audit_log` entry. For a session with no known project (including ordinary, non-`/task` conversation), permission evaluation SHALL be unchanged from before this change.

#### Scenario: Read action on a read-only project is allowed

- **WHEN** a project-scoped session for a project with `writable=0` requests a `read` action that is not in the MCP whitelist
- **THEN** the action is allowed

#### Scenario: Write action on a read-only project is denied without global bypass

- **WHEN** a project-scoped session for a project with `writable=0` and global bypass off requests a `write` or `execute` action that is not in the MCP whitelist
- **THEN** the action is denied
- **AND** an `audit_log` entry is recorded

#### Scenario: Write action on a writable project is allowed

- **WHEN** a project-scoped session for a project with `writable=1` requests a `write` or `execute` action that is not in the MCP whitelist
- **THEN** the action is allowed regardless of the global bypass flag

#### Scenario: MCP-whitelisted actions bypass project gating

- **WHEN** a project-scoped session requests an action whose title is in the MCP allowed-titles whitelist
- **THEN** the action is allowed, independent of the project's `writable` flag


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
### Requirement: /task auto-executes the original description in the newly opened session

After the new topic's session is opened (with or without a matched project), the system SHALL send the full, unmodified text following `/task` as the first prompt to that session, following the same placeholder-message, streamed-reply-collection, timeout, and error-handling flow used for ordinary conversation turns. The reply the group receives from the `/task` command itself SHALL only confirm that a new topic was opened; it SHALL NOT wait for the task execution to complete. The execution result SHALL appear as an edited reply inside the new topic.

#### Scenario: Task description executes automatically after topic creation

- **WHEN** `/task 到 crm-tool 專案中，執行 crm 更新流程` opens a new topic
- **THEN** the group that issued `/task` receives a short confirmation that the topic was opened
- **AND** the new topic receives a placeholder message that is later edited to the agent's execution result for the full original description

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