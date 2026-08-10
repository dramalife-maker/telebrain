## MODIFIED Requirements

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
