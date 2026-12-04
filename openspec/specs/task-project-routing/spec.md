# task-project-routing Specification

## Purpose

TBD - created by archiving change 'task-project-routing'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/brain.rs`（`extract_task`：PLAN mode 抽取專案與
濃縮標題、`open_thread_session`）、`src/main.rs`（`open_task_topic`：開 topic、登記
session、背景自動執行原句）、`src/commands.rs`（`take_task`／`--agent` flag 解析）。

## Requirements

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
