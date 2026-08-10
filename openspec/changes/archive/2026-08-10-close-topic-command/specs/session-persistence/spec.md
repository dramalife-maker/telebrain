## ADDED Requirements

### Requirement: Closing a topic deletes the persisted session row

When an admin successfully closes a topic via `/close`, the system SHALL delete the `sessions` table row for that `(chat_id, thread_id)`. After deletion, a later message or slash trigger for the same key MUST open or resume only by the normal passive path with no row present — i.e. open a fresh session — and MUST NOT use a previously stored `acp_session_id` for that key.

#### Scenario: /close removes the sessions row

- **GIVEN** a `sessions` row exists for `(A, 42)` with `acp_session_id = S1`
- **WHEN** `/close` succeeds for that topic
- **THEN** `get_session(A, 42)` returns no row

#### Scenario: Activity after /close does not resume S1

- **GIVEN** `/close` deleted the row for `(A, 42)` that had `acp_session_id = S1`
- **WHEN** a message arrives for `(A, 42)`
- **THEN** the system opens a new session
- **AND** the system MUST NOT call `resume_session` with `S1`
