## ADDED Requirements

### Requirement: Caller can fetch one schedule by id

The system SHALL expose an MCP tool `schedule_get` that accepts a `schedule_id` and returns a human-readable summary of that schedule. The summary SHALL include the schedule's `prompt` in full, without truncation, using the same single-schedule summary format as successful `schedule_add` / `schedule_edit` confirmations. When no schedule exists for the given id, the tool SHALL return an error string and SHALL NOT invent or return another schedule's data. Done and otherwise inactive schedules that still exist in storage SHALL be returned normally (with their status visible in the summary).

#### Scenario: Getting an existing schedule returns full details including prompt

- **WHEN** `schedule_get` is called with the id of an existing schedule
- **THEN** the returned text contains that schedule's id, title, kind, and the exact full `prompt` stored for it (no truncation ellipsis for a prompt longer than 60 characters)

##### Example: long prompt is not truncated

- **GIVEN** a schedule whose `prompt` is 80 characters long
- **WHEN** `schedule_get` is called with that schedule's id
- **THEN** the returned text contains all 80 characters of the `prompt` and does not append an ellipsis after the first 60 characters

#### Scenario: Missing schedule id returns an error

- **WHEN** `schedule_get` is called with an id that does not exist
- **THEN** the returned text indicates an error and mentions that schedule id
