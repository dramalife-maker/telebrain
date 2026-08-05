## ADDED Requirements

### Requirement: Sessions are persisted in a dedicated table, not the task-oriented runs table

The system SHALL persist each `(chat_id, thread_id)` session's `acp_session_id`, `agent`, and `project_id` in a `sessions` table. The system SHALL NOT use the `runs` table for this purpose, and the `runs` table SHALL be removed.

#### Scenario: A new session is persisted after opening

- **WHEN** a session is opened for a `(chat_id, thread_id)` that has no existing `sessions` row
- **THEN** a row is written to `sessions` recording that `chat_id`, `thread_id`, `acp_session_id`, `agent`, and `project_id`

#### Scenario: The runs table no longer exists

- **WHEN** the database schema is inspected
- **THEN** no `runs` table is defined

### Requirement: Sessions resume passively, not eagerly on startup

Telebrain SHALL NOT resume any persisted session when the process starts. A session SHALL only be resumed when a message or slash-command trigger arrives for its `(chat_id, thread_id)`.

#### Scenario: Startup does not resume any session

- **WHEN** telebrain starts and `sessions` contains rows from a previous run
- **THEN** no `AgentBackend.resume_session()` call is made during startup

#### Scenario: A message triggers resume for its own thread only

- **WHEN** a message arrives for a `(chat_id, thread_id)` that has a `sessions` row but no live in-memory session
- **THEN** the system calls `resume_session()` using that row's `acp_session_id` and `agent`
- **AND** no other `(chat_id, thread_id)` with a `sessions` row is resumed as a side effect

### Requirement: A failed resume falls back to opening a fresh session silently

When `resume_session()` fails for a given `(chat_id, thread_id)`, the system SHALL open a new session for that key instead, and SHALL process the triggering message using the new session. The system SHALL NOT send the user a message stating that prior context was lost.

#### Scenario: Resume failure opens a fresh session

- **WHEN** `resume_session()` raises or fails for a `(chat_id, thread_id)` with a `sessions` row
- **THEN** the system calls `open_session()` for that key
- **AND** the triggering message is processed using the newly opened session
- **AND** the `sessions` row for that key is updated with the new `acp_session_id`

#### Scenario: No "memory lost" notice is sent

- **WHEN** a resume failure causes a fresh session to be opened
- **THEN** the reply the user receives contains no statement that prior conversation context was lost

### Requirement: Thread routing feeds messages to the existing session instead of creating new run records

When a message arrives for a `thread_id` that already has an associated session, the system SHALL route that message to the existing session (resuming it first if it is not currently live) rather than creating a new persisted record for the message.

#### Scenario: A follow-up message in a topic reuses the topic's session

- **WHEN** a second message arrives in a topic whose `(chat_id, thread_id)` already has a `sessions` row
- **THEN** the system prompts the existing (or passively resumed) session with that message
- **AND** no new row is created to represent this message

#### Scenario: A busy session defers the new message

- **WHEN** a message arrives for a `(chat_id, thread_id)` whose session currently has an in-flight `prompt()` call
- **THEN** the system replies that the earlier work has not finished
- **AND** does not start a second concurrent `prompt()` call on that session

### Requirement: Topics execute in parallel, not through a serialized queue

The system SHALL NOT serialize execution across different `(chat_id, thread_id)` sessions through a shared queue. Sessions for different threads SHALL be able to have `prompt()` calls in flight at the same time.

#### Scenario: Two topics run concurrently

- **WHEN** topic A's session has an in-flight `prompt()` call
- **AND** a message arrives for topic B, a different `(chat_id, thread_id)`
- **THEN** topic B's session begins processing its message without waiting for topic A to finish

### Requirement: No durable history of past task executions is retained

The system SHALL NOT persist a queryable record of past task executions (their outcome status, output, or error) beyond what is visible in the Telegram topic's own message history. The `audit_log` table SHALL remain unaffected by this requirement.

#### Scenario: No queryable execution history exists

- **WHEN** the database schema is inspected after this change
- **THEN** there is no table or column that records a history of past task executions' outcomes independent of the Telegram messages already sent

#### Scenario: audit_log is unaffected

- **WHEN** a permission overreach attempt or scheduler error occurs
- **THEN** it is still recorded in `audit_log` exactly as before this change
