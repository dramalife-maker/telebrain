## MODIFIED Requirements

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
