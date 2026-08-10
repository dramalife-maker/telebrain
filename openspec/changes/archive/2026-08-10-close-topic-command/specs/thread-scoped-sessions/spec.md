## ADDED Requirements

### Requirement: Topics may be closed through a slash command in the invoking chat

Agents SHALL NOT close topics on their own. An admin-issued slash command SHALL be able to close the current topic in the same `chat_id` the command was issued in, using the chat adapter `close_thread` path. Closing SHALL remove the in-memory session for that `(chat_id, thread_id)`.

#### Scenario: Slash command closes the current topic

- **WHEN** an allowed admin issues the close-topic slash command inside topic `T` of chat `A`
- **THEN** the system closes topic `T` in chat `A`
- **AND** the live session for `(A, T)` is removed from the registry

#### Scenario: Agents cannot close a topic

- **WHEN** an agent is running inside any session
- **THEN** the agent has no tool available that closes a topic
