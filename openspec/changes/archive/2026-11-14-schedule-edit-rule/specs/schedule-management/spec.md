## ADDED Requirements

### Requirement: Panel edits the schedule rule and kind

`PUT /api/schedules/{id}` SHALL accept optional `cron` and `is_recurring`, which SHALL be sent together. When they are present the system SHALL validate the rule with the same rules and error texts as MCP `schedule_edit`, SHALL set `next_run` to the next occurrence after the current time, SHALL reject a rule whose first run has passed with HTTP 400, and SHALL keep `paused_at` unchanged. A request with an `agent` field SHALL set `kind` to `agent`; a request without it SHALL set `kind` to `static` and clear `agent_type`, `agent_model` and `project_id`. Editing a done schedule SHALL fail with HTTP 400.

#### Scenario: Change a weekly rule to daily

- **GIVEN** active schedule 1 with `cron` `0 9 * * 1`
- **WHEN** the panel sends `PUT /api/schedules/1` with `cron` `0 7 * * *` and `is_recurring` true
- **THEN** `GET /api/schedules/1` returns `cron` `0 7 * * *` and `next_run` is the next 07:00 in `scheduler.timezone`, expressed in UTC

#### Scenario: Rule without is_recurring

- **WHEN** the panel sends `cron` without `is_recurring`
- **THEN** the response is HTTP 400 and the schedule is unchanged

#### Scenario: Paused schedule keeps paused

- **GIVEN** a paused schedule
- **WHEN** the panel changes its rule
- **THEN** `paused_at` is unchanged

#### Scenario: Agent schedule becomes a reminder

- **GIVEN** an agent schedule with a project
- **WHEN** the panel sends `PUT` without `agent`
- **THEN** `kind` is `static` and `agent_type`, `agent_model` and `project_id` are null
