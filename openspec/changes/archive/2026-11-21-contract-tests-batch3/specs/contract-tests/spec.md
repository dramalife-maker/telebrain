## ADDED Requirements

### Requirement: Third scenario batch for session resume, agent switch and memory notifications

The suite SHALL include tests that pass against the Rust executable, run twice, for these Requirements: `session-persistence` "Sessions resume passively, not eagerly on startup" and "A failed resume falls back to opening a fresh session silently"; `switch-agent` "/agent switches the current chat or topic session to a named enabled agent", "Invalid or missing /agent name is rejected without mutating the session" and "Successful /agent summarizes the live session then injects the stored summary"; `session-reset-summary` "Agent switch summarizes any live session key before close" and "Agent-switch rebuilt sessions receive the stored summary"; and `explicit-long-term-memory` "Successful add notifies a live main-chat session when present" and "Successful update notifies a live main-chat session when present". Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written for that Requirement in `openspec/specs`. The fake agent SHALL be extended only as needed to drive and observe these scenarios, such as answering or failing `session/resume` and recording which session ids were resumed. The harness SHALL be able to restart the executable on the same database and to configure more than one agent. The first and second batches SHALL keep passing against the Rust executable.

#### Scenario: Restart resumes only on demand

- **GIVEN** a main-chat session that exchanged one message, after which the executable is restarted on the same database
- **WHEN** no message arrives for 2 seconds after startup
- **THEN** the fake agent receives no `session/resume`
- **AND** the next message to that chat makes the fake agent receive `session/resume` with the stored session id and no new briefing

#### Scenario: Failed resume opens a fresh session silently

- **GIVEN** a stored session and a fake agent that fails `session/resume`
- **WHEN** a message arrives for that chat
- **THEN** a new agent session receives the briefing and the message is answered
- **AND** the fake Bot API receives no message saying prior context was lost

#### Scenario: Agent switch carries the summary

- **GIVEN** two enabled agents `a1` and `a2` and a live main-chat session on `a1`
- **WHEN** the admin sends `/agent a2` and the fake agent answers the summary request with `上次在談報價`
- **THEN** the next message opens a session on `a2` whose received context contains `上次在談報價`

#### Scenario: Memory add notifies the live main chat

- **GIVEN** a live main-chat session
- **WHEN** the brain calls `memory_add` with global content `喜歡簡短回覆`
- **THEN** that session receives a silent prompt containing `喜歡簡短回覆`

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first, second and third batch test passes both times
