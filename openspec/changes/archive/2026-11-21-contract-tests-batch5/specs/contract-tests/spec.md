## ADDED Requirements

### Requirement: Fifth scenario batch for schedules

The suite SHALL include tests that pass against the Rust executable, run twice, for the `schedule-management` Requirements listed in the `contract-tests-batch5` proposal. Each test SHALL name the capability and Requirement it verifies and SHALL follow the scenarios written for that Requirement in `openspec/specs`. Trigger behavior SHALL be verified through `schedule_execute` where the Requirement allows it; a time-driven trigger test SHALL be included only if it completes within 90 seconds, otherwise its omission SHALL be recorded in the README. The harness and fakes SHALL be extended only as needed. The first to fourth batches SHALL keep passing against the Rust executable.

#### Scenario: Static schedule sends its content verbatim

- **GIVEN** an active static schedule for the home chat with content `記得喝水`
- **WHEN** the brain calls `schedule_execute` for it
- **THEN** the fake Bot API receives a message to the home chat whose text is exactly `記得喝水`
- **AND** the schedule's lifecycle fields are not advanced

#### Scenario: Invalid schedule is rejected

- **WHEN** the brain calls `schedule_add` with an invalid rule
- **THEN** the tool returns the Rust validation error and no schedule is stored

#### Scenario: Batch is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every first to fifth batch test passes both times
