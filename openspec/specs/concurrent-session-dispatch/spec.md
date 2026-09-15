# concurrent-session-dispatch Specification

## Purpose

TBD - created by archiving change 'concurrent-session-dispatch'. Update Purpose after archive.

## Requirements

### Requirement: Messages for different sessions are dispatched concurrently

The main message loop SHALL dispatch the non-command portion of message handling (mention gating, thread routing, and brain invocation) onto an independently scheduled task per incoming message, keyed implicitly by the message's chat_id and thread_id, so that a long-running agent turn for one session SHALL NOT delay the loop from beginning work on a message belonging to a different session (different chat_id, or same chat_id with a different thread_id). Admin-only slash commands SHALL continue to be processed synchronously on the main loop and SHALL NOT be dispatched this way.

#### Scenario: A busy session does not delay a different chat

- **GIVEN** a session for chat A is in the middle of a long-running agent turn
- **WHEN** a new message arrives for chat B
- **THEN** the system SHALL begin processing chat B's message without waiting for chat A's turn to finish

#### Scenario: A busy session does not delay a different topic in the same chat

- **GIVEN** a session for chat A / thread 1 is in the middle of a long-running agent turn
- **WHEN** a new message arrives for chat A / thread 2
- **THEN** the system SHALL begin processing the thread 2 message without waiting for the thread 1 turn to finish

#### Scenario: Admin commands remain synchronous

- **WHEN** the admin sends a recognized slash command
- **THEN** the system SHALL process it on the main loop without dispatching it to a concurrent task


<!-- @trace
source: concurrent-session-dispatch
updated: 2026-09-15
code:
  - src/telegram_user/mod.rs
  - src/telegram_user/receive.rs
  - src/chat/telegram.rs
  - src/brain.rs
  - src/main.rs
-->

---
### Requirement: Per-message dispatch failures are handled at the point of dispatch

When a dispatched message's handling fails, the system SHALL log the failure and reply to the originating chat/thread with an error message, without relying on the main loop to observe or process that outcome.

#### Scenario: Dispatched message handling returns an error

- **WHEN** handling a dispatched message fails with an error
- **THEN** the system SHALL log the error
- **AND** the system SHALL send an error reply to the message's originating chat_id and thread_id

#### Scenario: Dispatched message handling panics

- **WHEN** handling a dispatched message panics
- **THEN** the system SHALL log the panic
- **AND** the panic SHALL NOT terminate the main message loop or affect any other in-flight session


<!-- @trace
source: concurrent-session-dispatch
updated: 2026-09-15
code:
  - src/telegram_user/mod.rs
  - src/telegram_user/receive.rs
  - src/chat/telegram.rs
  - src/brain.rs
  - src/main.rs
-->

---
### Requirement: Shutdown and apply-and-restart drain in-flight session work

When the application begins shutting down (on receiving a shutdown signal) or begins an apply-and-restart cycle (on receiving an apply request), the system SHALL stop accepting new messages from the incoming stream and SHALL wait for currently in-flight concurrently-dispatched session tasks to complete, up to a fixed timeout of 60 seconds, before proceeding with the rest of the teardown sequence. Tasks still running after the timeout SHALL NOT be explicitly cancelled; they SHALL be allowed to end as a side effect of process/runtime teardown.

#### Scenario: In-flight session finishes within the drain timeout

- **GIVEN** a session task is in flight when a shutdown signal is received
- **WHEN** that task completes within 60 seconds
- **THEN** the shutdown sequence SHALL proceed only after that task completes

#### Scenario: In-flight session exceeds the drain timeout

- **GIVEN** a session task is in flight when a shutdown signal is received
- **WHEN** that task has not completed after 60 seconds
- **THEN** the system SHALL stop waiting and proceed with the rest of the teardown sequence
- **AND** the system SHALL log that the timeout was reached

#### Scenario: Apply-and-restart also drains in-flight sessions

- **GIVEN** a session task is in flight when an apply-and-restart request is received
- **WHEN** the request is processed
- **THEN** the system SHALL apply the same drain-with-timeout behavior before tearing down the current runtime

<!-- @trace
source: concurrent-session-dispatch
updated: 2026-09-15
code:
  - src/telegram_user/mod.rs
  - src/telegram_user/receive.rs
  - src/chat/telegram.rs
  - src/brain.rs
  - src/main.rs
-->