## ADDED Requirements

### Requirement: Private chat names do not depend on update entities

When an observed private-chat message's update carries no entity for the other user, the user client SHALL fill the chat title and the sender name from names it already knows for that user id: users seen in earlier updates, the recent dialogs, or a lookup through the existing live connection. A lookup SHALL NOT open another session and SHALL NOT delay delivering the observed message to the inbox for more than five seconds. When no name is found, the title and sender SHALL stay empty and the message SHALL still be observed.

#### Scenario: Short private message without entities

- **GIVEN** the user client has seen user `998298415` named `小美` in an earlier update or in the recent dialogs
- **WHEN** a private message from that user arrives as a short update with no user entity
- **THEN** the observed message has chat title `小美` and sender `小美`

#### Scenario: Unknown user still observed

- **GIVEN** no name is known or found for user `555`
- **WHEN** a private message from that user arrives without entities
- **THEN** the message is observed with no chat title and no sender name

### Requirement: Observed-message log records values

The log entry written for each observed message SHALL record the thread id and chat title as their values, and as empty when absent, never as memory addresses. It SHALL NOT include the message text.

#### Scenario: Log of a topic message

- **WHEN** a message in topic `42` of chat `工作群` is observed
- **THEN** the log entry has `thread_id=42` and `chat_title=工作群`
