## MODIFIED Requirements

### Requirement: Non-forum group_id passes startup preflight with a warning

When telebrain runs startup preflight against `chat.group_id` and that chat is not a Telegram forum, the system SHALL treat preflight as successful and SHALL NOT abort process startup for that reason. When the chat is a **private** chat and `getMe.has_topics_enabled` is true, the system SHALL NOT emit the Topics-unavailable warning that claims task topics cannot be opened; it MAY log that private-chat topics are available. When the chat is otherwise non-forum (including private chat with `has_topics_enabled` false, or a non-forum group/supergroup), the system SHALL emit a warning that task topics cannot be opened there. The system SHALL NOT require administrator or manage-topics rights for non-forum chats during this preflight.

#### Scenario: Private chat with topics mode skips cannot-open warning

- **GIVEN** `group_id` is a private chat and `has_topics_enabled` is true
- **WHEN** startup preflight runs
- **THEN** preflight returns success
- **AND** the log does not claim that task topics cannot be opened in that chat

#### Scenario: Private chat without topics mode still warns

- **GIVEN** `group_id` is a private chat and `has_topics_enabled` is false or absent
- **WHEN** startup preflight runs
- **THEN** preflight returns success
- **AND** a warning is logged that task topics cannot be opened in that chat

#### Scenario: Non-forum group without Topics allows startup

- **WHEN** startup preflight runs for a non-forum group/supergroup `group_id`
- **THEN** preflight returns success with Topics-unavailable warning semantics
