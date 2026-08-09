## MODIFIED Requirements

### Requirement: User can force-reload the brain session via slash command

The system SHALL expose a Telegram slash command `/reset` that forces the session registered for the `(chat_id, thread_id)` where the command was issued to close (if open) and open a new session with a fresh briefing. Messages that look like this command MUST be handled on the deterministic command path and MUST NOT be forwarded to that session as a normal user prompt. When the session registered for that `(chat_id, thread_id)` is currently processing a turn (has an in-flight `prompt()` call), the system SHALL cancel that turn and wait for it to release its lock before closing the session, rather than closing the underlying connection while the turn is still in flight. The new session SHALL retain the `(chat_id, thread_id)`'s previously bound `project_id` and `agent`, if any were previously recorded for that key — `/reset` SHALL NOT reset either binding to the brain's defaults. When `/reset` is issued for a main-chat key (operator home classification from `configurable-home-thread`) and a live in-memory session exists for that key, the system SHALL attempt the main-chat continuation-summary turn defined by `session-reset-summary` before closing that live session.

#### Scenario: Reset closes and reopens the session for the current chat/thread

- **WHEN** the allowed user sends `/reset` in an allowed chat
- **THEN** telebrain closes the session registered for that `(chat_id, thread_id)` if one exists, opens a new session for the same key, sends the briefing to that new session, and replies to the user with a confirmation that the session was reloaded

#### Scenario: Main-chat reset attempts continuation summary before close

- **WHEN** the allowed user sends `/reset` in a main-chat key while a live session exists for that key
- **THEN** telebrain attempts the continuation-summary turn for that live session before closing it
- **AND** the user-visible reload confirmation does not depend on summary success

#### Scenario: Configured home reset summarizes; General on group_id does not

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **WHEN** the allowed user sends `/reset` in `(G, "42")` with a live session
- **THEN** telebrain attempts the continuation-summary turn before close
- **WHEN** the allowed user sends `/reset` in `(G, None)` with a live session
- **THEN** telebrain does not attempt the main-chat continuation-summary turn for that key
