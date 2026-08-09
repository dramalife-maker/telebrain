## MODIFIED Requirements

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
