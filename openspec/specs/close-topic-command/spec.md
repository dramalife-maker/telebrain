# close-topic-command Specification

## Purpose

TBD - created by archiving change 'close-topic-command'. Update Purpose after archive.

## Requirements

### Requirement: Admin can close the current topic with /close

The system SHALL recognize an admin-only slash command `/close` with no parameters. When issued inside a non-home topic (message has a non-null `thread_id` that is not the operator home thread for that chat), the system SHALL: cancel an in-flight turn for that `(chat_id, thread_id)` if busy; call the chat adapter `close_thread`; remove the in-memory session slot; and delete the `sessions` table row for that key. For Telegram, `close_thread` SHALL call `closeForumTopic` when the chat is a forum supergroup (negative `chat_id`), and SHALL call `deleteForumTopic` when the chat is a private chat (positive `chat_id`). The system SHALL reply with a plain-text confirmation or error string in the same topic.

#### Scenario: /close closes Telegram topic and deletes session row

- **GIVEN** admin is inside topic `42` of forum chat `A` (negative chat id), and that topic is not the operator home
- **WHEN** admin sends `/close`
- **THEN** the system closes forum topic `42` in chat `A` via `closeForumTopic`
- **AND** the `sessions` row for `(A, 42)` is deleted
- **AND** the in-memory registry no longer has `(A, 42)`

#### Scenario: /close in private chat deletes the topic

- **GIVEN** admin is inside topic `42` of private chat `975702961`
- **WHEN** admin sends `/close`
- **THEN** the system deletes forum topic `42` via `deleteForumTopic`
- **AND** the `sessions` row for `(975702961, 42)` is deleted

##### Example: API by chat id sign

| chat_id | Telegram API |
| --- | --- |
| negative (forum) | `closeForumTopic` |
| positive (private) | `deleteForumTopic` |

#### Scenario: Subsequent activity opens a fresh session

- **GIVEN** `/close` has deleted the `sessions` row for `(A, 42)`
- **WHEN** a later message arrives for `(A, 42)` (including after a manual Telegram reopen on a forum)
- **THEN** the system opens a new session for that key
- **AND** the system MUST NOT resume a prior `acp_session_id` for that key


<!-- @trace
source: close-private-delete-topic
updated: 2026-08-10
code:
  - README.md
  - src/commands.rs
  - src/chat/mod.rs
  - src/chat/telegram.rs
-->

---
### Requirement: /close refuses General and home threads

When `/close` is issued without a topic `thread_id`, or when the target thread is the operator home for `chat.group_id` (configured `home_thread_id`, or General when home is unset and the command is in that main key), the system SHALL NOT call `close_thread` and SHALL NOT delete a `sessions` row. The system SHALL return a usage or error string.

#### Scenario: /close in General is rejected

- **WHEN** admin sends `/close` in a conversation with `thread_id = None`
- **THEN** the system returns an error or usage string
- **AND** no `close_thread` call is made

#### Scenario: /close on home thread is rejected

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **WHEN** admin sends `/close` inside topic `42` of chat `G`
- **THEN** the system returns an error string
- **AND** topic `42` remains open on Telegram
- **AND** any `sessions` row for `(G, 42)` remains


<!-- @trace
source: close-topic-command
updated: 2026-08-10
code:
  - README.md
  - src/brain.rs
  - src/commands.rs
  - src/main.rs
-->

---
### Requirement: /close cancels a busy turn before closing

If the session for the target `(chat_id, thread_id)` is busy when `/close` runs, the system SHALL cancel the in-flight turn before closing the Telegram topic and deleting the session row.

#### Scenario: Busy topic still closes

- **GIVEN** a prompt is in flight for `(A, 42)`
- **WHEN** admin sends `/close` in that topic
- **THEN** the in-flight turn is cancelled
- **AND** the topic is closed and the session row deleted

<!-- @trace
source: close-topic-command
updated: 2026-08-10
code:
  - README.md
  - src/brain.rs
  - src/commands.rs
  - src/main.rs
-->