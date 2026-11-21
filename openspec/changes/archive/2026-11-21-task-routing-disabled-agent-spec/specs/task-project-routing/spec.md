## MODIFIED Requirements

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
