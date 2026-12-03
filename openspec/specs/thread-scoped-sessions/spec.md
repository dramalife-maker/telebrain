# thread-scoped-sessions Specification

## Purpose

TBD - created by archiving change 'thread-scoped-reply-channel'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/sessions.rs`（`(chat_id, thread_id)` 一對一登記表）、
`src/brain.rs`、`src/main.rs`（`/task` 只在下指令當下的群組開新 topic；session 只活在
process 記憶體，重啟即清空）。

## Requirements

### Requirement: Each chat/thread maps to exactly one session

The system SHALL maintain a session registry keyed by `(chat_id, thread_id)`, where `thread_id` MAY be `None` to represent a chat's General / non-topic conversation after Telegram normalization. For a given key, the system SHALL reuse the existing session if one is alive, and SHALL open a new session only when none exists for that key. When `chat.home_thread_id` is set, the operator home key for `chat.group_id` SHALL be that non-`None` thread id; that SHALL NOT collapse other threads of the same chat into one session. A message that discusses a sent advice SHALL NOT use this registry; it SHALL go to the session of that advice.

#### Scenario: Existing session is reused for the same chat and thread

- **WHEN** a message arrives for a `(chat_id, thread_id)` that already has a live session
- **THEN** that session handles the message
- **AND** no additional session is opened for that key

#### Scenario: A new session is opened when none exists for the key

- **WHEN** a message arrives for a `(chat_id, thread_id)` with no live session
- **THEN** the system opens a new session for that key before handling the message

#### Scenario: General conversation uses a null thread_id

- **WHEN** a user sends a message in a group's general conversation (not inside any topic)
- **THEN** the session key uses `thread_id = None`

#### Scenario: Configured home thread is its own session key

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **WHEN** a message arrives in topic `42` of chat `G`
- **THEN** the session key is `(G, "42")`
- **AND** it is distinct from `(G, None)`

#### Scenario: Advice reply bypasses the home session

- **GIVEN** `group_id = G`, `home_thread_id = 42` and advice `#12` sent in topic `42`
- **WHEN** a message in topic `42` replies to the advice message of `#12`
- **THEN** the session of `#12` handles it and the session `(G, "42")` receives no turn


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
### Requirement: New topics are opened only through a slash command, scoped to the invoking chat

Agents SHALL NOT be able to open a new topic on their own initiative. A new topic SHALL be created only in response to a user-issued slash command, and the topic SHALL be opened in the same `chat_id` the command was issued in — including private chats when the bot private-topics mode allows `createForumTopic`. The system SHALL NOT accept a target `chat_id` different from the one the command was issued in.

#### Scenario: Slash command opens a topic in the current chat

- **WHEN** an allowed user issues the new-topic slash command inside chat `A`
- **THEN** the system opens a new topic in chat `A`
- **AND** a new session is registered for `(A, <new topic id>)`

#### Scenario: Slash command opens a topic in a private chat

- **GIVEN** the bot has `has_topics_enabled = true`
- **WHEN** an allowed user issues `/task` inside a private chat with the bot
- **THEN** the system opens a new topic in that private chat
- **AND** a new session is registered for that private chat and topic id

#### Scenario: Agents cannot initiate a new topic

- **WHEN** an agent is running inside any session
- **THEN** the agent has no tool available to it that creates a new topic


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
### Requirement: Sessions do not persist across telebrain restarts

The session registry SHALL be held in the main telebrain process's memory only. A telebrain restart SHALL clear the registry; a subsequent message or slash command for a previously-known `(chat_id, thread_id)` SHALL open a fresh session rather than resuming the prior one.

#### Scenario: Restart clears the registry

- **WHEN** telebrain restarts
- **THEN** the session registry is empty
- **AND** the next message for any `(chat_id, thread_id)` opens a new session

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
### Requirement: Topics may be closed through a slash command in the invoking chat

Agents SHALL NOT close topics on their own. An admin-issued slash command SHALL be able to close the current topic in the same `chat_id` the command was issued in, using the chat adapter `close_thread` path. Closing SHALL remove the in-memory session for that `(chat_id, thread_id)`.

#### Scenario: Slash command closes the current topic

- **WHEN** an allowed admin issues the close-topic slash command inside topic `T` of chat `A`
- **THEN** the system closes topic `T` in chat `A`
- **AND** the live session for `(A, T)` is removed from the registry

#### Scenario: Agents cannot close a topic

- **WHEN** an agent is running inside any session
- **THEN** the agent has no tool available that closes a topic

<!-- @trace
source: close-topic-command
updated: 2026-08-10
code:
  - README.md
  - src/brain.rs
  - src/commands.rs
  - src/main.rs
-->