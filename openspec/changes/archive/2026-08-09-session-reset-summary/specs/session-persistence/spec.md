## MODIFIED Requirements

### Requirement: Sessions are persisted in a dedicated table, not the task-oriented runs table

The system SHALL persist each `(chat_id, thread_id)` session's `acp_session_id`, `agent`, `project_id`, and optional `summary` in a `sessions` table. The `summary` column SHALL be NULL-able text holding at most one overwriteable continuation summary for that key. The system SHALL NOT use the `runs` table for this purpose, and the `runs` table SHALL be removed. When the system upserts a sessions row for reasons other than writing a new summary, it SHALL preserve any previously stored non-NULL `summary` for that key.

#### Scenario: A new session is persisted after opening

- **WHEN** a session is opened for a `(chat_id, thread_id)` that has no existing `sessions` row
- **THEN** a row is written to `sessions` recording that `chat_id`, `thread_id`, `acp_session_id`, `agent`, and `project_id`

#### Scenario: The runs table no longer exists

- **WHEN** the database schema is inspected
- **THEN** no `runs` table is defined

#### Scenario: Session summary can be stored and overwritten

- **WHEN** the system writes a non-empty continuation summary for an existing `(chat_id, thread_id)` sessions row
- **THEN** that row's `summary` column equals the new text
- **AND** a later non-empty summary write for the same key replaces the previous value

#### Scenario: Unrelated session upsert preserves summary

- **WHEN** a sessions row already has a non-NULL `summary`
- **AND** the system upserts that row to update `acp_session_id`, `agent`, or `project_id` without a new summary write
- **THEN** the row's `summary` remains the previous value

## ADDED Requirements

### Requirement: Existing databases gain a sessions.summary column on open

When telebrain opens an existing SQLite database whose `sessions` table lacks a `summary` column, it SHALL add a NULL-able `summary` TEXT column without dropping session rows. Rows that predate the column SHALL read as NULL summary until a summary is written.

#### Scenario: Legacy sessions table is migrated

- **WHEN** telebrain opens a database whose `sessions` table has no `summary` column
- **THEN** after open, the `sessions` table has a NULL-able `summary` TEXT column
- **AND** existing session rows remain queryable
