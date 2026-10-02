## ADDED Requirements

### Requirement: Interactive brain reopens the session after a prompt timeout

When an interactive brain prompt turn for a registered `(chat_id, thread_id)` fails with an agent prompt-execution timeout, the system SHALL, after presenting the timeout error on that turn's reply path, close the timed-out session for that key and open a new session for the same key using the same binding and briefing rules as a normal session open for that key. The system SHALL NOT require a process restart and SHALL NOT require the user to issue `/reset` before the next ordinary user message on that key can use a live session. The system SHALL NOT attempt the continuation-summary turn on this timeout-recovery path. Manual `/reset` behavior SHALL remain unchanged.

#### Scenario: Timeout recovery leaves a usable session without restart

- **WHEN** an interactive brain prompt for a `(chat_id, thread_id)` fails with a prompt-execution timeout
- **AND** the timeout error reply for that turn has been handled
- **THEN** the timed-out session for that key is no longer the live registered session
- **AND** a new session for the same key is opened (or the next ordinary ensure path can open one) without restarting the telebrain process
- **AND** a subsequent ordinary user message on that key does not depend on `/reset` to obtain a live session

#### Scenario: Timeout recovery skips continuation summary

- **WHEN** interactive brain timeout recovery closes a timed-out session for any key
- **THEN** the system does not attempt the continuation-summary turn as part of that recovery close
