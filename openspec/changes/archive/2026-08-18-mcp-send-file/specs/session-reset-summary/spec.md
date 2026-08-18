## MODIFIED Requirements

### Requirement: Summary failures do not block close or clear prior summary

If the summary prompt fails, times out, or returns only blank text, the system SHALL leave any existing `sessions.summary` value unchanged, SHALL still close (and when applicable reload) the session, and SHALL NOT send the user an error dedicated to summarization failure. If the summary turn nonetheless enqueues a `send_message` or `send_file` relay entry for that conversation key, the system SHALL discard that relay entry so it is not shown as the user's next reply and no document from that turn is delivered.

#### Scenario: Failed summary keeps previous value and still closes

- **WHEN** a main-chat summary turn errors or times out during TTL replacement or `/reset`
- **AND** that sessions row already had a non-NULL `summary`
- **THEN** the stored `summary` remains the previous value
- **AND** the session is still closed (and reloaded when the trigger was `/reset`)

#### Scenario: Accidental send_message during summary is dropped

- **WHEN** the summary turn causes a `send_message` relay entry for that main-chat key
- **THEN** that relay entry is discarded before control returns to the user-visible reload or next prompt path
- **AND** the user does not receive that summary text as a normal bot reply from the summary turn

#### Scenario: Accidental send_file during summary is dropped

- **WHEN** the summary turn causes a `send_file` relay entry for that main-chat key
- **THEN** that relay entry is discarded before control returns to the user-visible reload or next prompt path
- **AND** the user does not receive that file as a document from the summary turn
