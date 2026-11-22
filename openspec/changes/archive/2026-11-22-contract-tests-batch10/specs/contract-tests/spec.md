## ADDED Requirements

### Requirement: Tenth scenario batch for heartbeat, followups, datetime, project tools and send_file

The suite SHALL include tests that pass against the Rust executable, run twice, for every Requirement of `heartbeat`, `heartbeat-checklist-tools`, `async-mcp-followup` and `datetime-tools`, for `agent-reply-channel` "send_file accepts only files inside registered projects", and for the MCP tools `project_list` and `project_propose` as implemented by the Rust executable. Each test SHALL name the capability and Requirement or tool it verifies. Heartbeat and followup timing SHALL be driven deterministically through short configured intervals, configured active hours and scripted agent answers rather than repeated runs; a scenario that cannot complete deterministically within 90 seconds SHALL be omitted and recorded in the README. Tests SHALL NOT depend on the wall-clock time of day. The first to ninth batches SHALL keep passing against the Rust executable.

#### Scenario: HEARTBEAT_OK is suppressed

- **GIVEN** a heartbeat interval short enough for the test and a non-empty `HEARTBEAT.md`
- **WHEN** the heartbeat fires and the fake agent answers `HEARTBEAT_OK`
- **THEN** the main session receives the heartbeat prompt and the fake Bot API receives no message

#### Scenario: Followup completes with the final result only

- **GIVEN** the brain created a followup due immediately
- **WHEN** the short-lived agent completes it with a final result
- **THEN** the resident brain receives one notice containing only the final result

#### Scenario: send_file outside projects is rejected

- **WHEN** the brain calls `send_file` with a path outside every registered project
- **THEN** the tool returns the Rust error and no file is sent

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to tenth batch test passes both times
