## ADDED Requirements

### Requirement: Schedule pause and resume

Pausing an `active` schedule SHALL set `paused_at` to the current UTC time and keep `next_run` unchanged. Resuming SHALL clear `paused_at` and set `next_run` to the next occurrence after the current time, without running occurrences missed while paused. Resuming a non-recurring schedule whose time has passed SHALL fail with an error asking to change the time first, leaving it paused. Pausing or resuming a `done` schedule SHALL fail. Pausing an already paused schedule, or resuming one that is not paused, SHALL succeed without change. Editing a paused schedule SHALL NOT resume it. Executing a paused schedule on demand SHALL run it and SHALL NOT change its paused state. The settings API SHALL expose `POST /api/schedules/{id}/pause` and `POST /api/schedules/{id}/resume`, and MCP SHALL expose `schedule_pause` and `schedule_resume` with the same behavior.

#### Scenario: Paused schedule does not trigger

- **GIVEN** a recurring schedule due now is paused
- **WHEN** the scheduler runs
- **THEN** the schedule does not trigger

#### Scenario: Resume skips missed occurrences

- **GIVEN** a schedule firing daily at 07:00 was paused for three days
- **WHEN** it is resumed at 10:00
- **THEN** `next_run` is 07:00 of the next day

#### Scenario: Expired one-time schedule

- **GIVEN** a paused one-time schedule whose time has passed
- **WHEN** the caller resumes it
- **THEN** resuming fails with `這個一次性排程的時間已過，請先修改時間`
- **AND** the schedule stays paused

### Requirement: Schedule run outcome is recorded

After each trigger and each on-demand execution, the system SHALL record on the schedule `last_run_at` in UTC, `last_result` and `last_error`. A successful static send or agent execution SHALL record `ok` and clear `last_error`. An agent execution error or timeout SHALL record `failed` with the error summary truncated to 500 characters. A trigger skipped for being too late SHALL record `skipped` and clear `last_error`. A failure to write the record SHALL be logged and SHALL NOT affect the chat notification or later triggers.

#### Scenario: Failure is recorded and notified

- **WHEN** an agent schedule's execution raises an error
- **THEN** `last_result` is `failed` with the error summary
- **AND** the failure notification is still sent to the schedule's chat

#### Scenario: Success clears the previous error

- **GIVEN** a schedule whose `last_result` is `failed`
- **WHEN** its next trigger succeeds
- **THEN** `last_result` is `ok` and `last_error` is null

##### Example: outcomes

| Trigger outcome | `last_result` | `last_error` |
| --------------- | ------------- | ------------ |
| static send | `ok` | null |
| agent success | `ok` | null |
| agent error | `failed` | error summary |
| agent timeout | `failed` | timeout summary |
| too late | `skipped` | null |

### Requirement: Schedule deletion and status filters

`DELETE /api/schedules/{id}` SHALL remove the schedule row regardless of status and SHALL return HTTP 404 when it does not exist. MCP `schedule_remove` SHALL keep marking the schedule `done`. `GET /api/schedules` and `GET /api/schedules/{id}` SHALL return `paused_at`, `last_run_at`, `last_result` and `last_error`. The `status` filter SHALL accept `active` for active and not paused, `paused` for active and paused, `failed` for active, not paused and `last_result` of `failed`, `done`, and `all` or omitted for every schedule.

#### Scenario: Delete a schedule

- **WHEN** the panel deletes schedule 5
- **THEN** `GET /api/schedules/5` returns HTTP 404

#### Scenario: Failed filter excludes paused

- **GIVEN** a paused schedule whose `last_result` is `failed`
- **WHEN** the panel requests `GET /api/schedules?status=failed`
- **THEN** the schedule is not included

## MODIFIED Requirements

### Requirement: Schedule lifecycle status transitions

A schedule's `status` SHALL be either `active` or `done`. An `active` schedule SHALL be paused when `paused_at` is set and SHALL NOT trigger while paused. A recurring schedule SHALL transition to `done` only when a caller explicitly cancels it, and SHALL be removed only when a caller deletes it; it SHALL NOT transition to `done` automatically due to execution failures. A non-recurring schedule SHALL transition to `done` automatically immediately after its single trigger fires, regardless of whether that trigger succeeded or failed.

#### Scenario: A recurring schedule fails repeatedly

- **WHEN** a recurring `active` schedule's trigger fails on consecutive occurrences
- **THEN** the schedule's `status` SHALL remain `active`

#### Scenario: A one-time schedule fires

- **WHEN** a non-recurring `active` schedule's single trigger fires
- **THEN** the system SHALL set the schedule's `status` to `done` after the trigger completes, whether the trigger succeeded or failed

#### Scenario: A caller cancels a recurring schedule

- **WHEN** a caller explicitly cancels an `active` recurring schedule
- **THEN** the system SHALL set the schedule's `status` to `done`

### Requirement: Schedule triggers do not persist run records or resumable sessions

Schedule triggers SHALL NOT create a record in the `runs` table and SHALL NOT persist a resumable agent session identifier. The only run data persisted SHALL be the latest outcome on the schedule row, as defined in "Schedule run outcome is recorded". Each `agent`-kind trigger SHALL start a new, independent agent conversation with no continuation from a prior trigger of the same schedule.

#### Scenario: Two consecutive triggers of the same recurring agent schedule

- **WHEN** a recurring `agent` schedule triggers twice in succession
- **THEN** the second trigger SHALL start a new agent conversation with no reference to the session from the first trigger, and neither trigger SHALL create a `runs` row

### Requirement: Schedule trigger failures are reported via chat, not silently persisted

When execution of a triggered schedule (static send or agent execution) raises an error, the system SHALL send a failure notification identifying the schedule to the schedule's `chat_id`/`message_thread_id`. The system SHALL NOT allow a trigger failure to be recorded only in application logs or the database without also notifying the chat. Recording the failure on the schedule row SHALL NOT replace or delay the chat notification. A bounded-timeout abandonment of an agent execution (initialization handshake or prompt execution exceeding its configured limit) SHALL be treated as an execution error for the purposes of this requirement, and SHALL be reported through the same chat notification path as any other execution failure.

#### Scenario: An agent schedule's execution raises an error

- **WHEN** an `agent` schedule's catalog agent execution raises an exception during a trigger
- **THEN** the system SHALL send a failure notification naming the schedule to its `chat_id`/`message_thread_id`

#### Scenario: An agent schedule's execution times out

- **WHEN** an `agent` schedule's catalog agent execution is abandoned due to exceeding its initialization or prompt-execution timeout
- **THEN** the system SHALL send a failure notification naming the schedule to its `chat_id`/`message_thread_id`, using the same notification path as a non-timeout execution error
