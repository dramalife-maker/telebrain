## MODIFIED Requirements

### Requirement: Active agent work API

The system SHALL expose `GET /api/followups` under the same same-origin check with an optional `status` of `active` (the default), `done` or `abandoned`, returning followups of that status with `id`, `title`, `status`, `agent_type`, `attempt_count`, `next_run` converted to `scheduler.timezone` in `YYYY-MM-DD HH:MM`, and `result_summary` (null when absent). Followups carry no project, so the response SHALL NOT include a `project` field. An unknown `status` SHALL return HTTP 400. When the store is unavailable the response SHALL be HTTP 503.

#### Scenario: Only active followups

- **GIVEN** one `active` and one `done` followup
- **WHEN** the panel requests `GET /api/followups`
- **THEN** only the active followup is returned

#### Scenario: Done followups

- **GIVEN** one `active` and one `done` followup with a result summary
- **WHEN** the panel requests `GET /api/followups?status=done`
- **THEN** only the done followup is returned with its `result_summary`

#### Scenario: Unknown status

- **WHEN** the panel requests `GET /api/followups?status=bogus`
- **THEN** the response is HTTP 400

#### Scenario: No project field

- **WHEN** the panel requests `GET /api/followups`
- **THEN** no returned followup has a `project` field
