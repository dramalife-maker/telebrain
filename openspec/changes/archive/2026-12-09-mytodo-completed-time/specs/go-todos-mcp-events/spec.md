## ADDED Requirements

### Requirement: Todo tools expose completion time

Each line of `mytodo_list` SHALL show `（完成 YYYY-MM-DD HH:MM）` in Asia/Taipei for a todo that has a completion time. `mytodo_list` with status `done` SHALL order todos by completion time, newest first, with todos without a completion time last. The MCP server SHALL provide `mytodo_completed` with a required `from` and an optional `to` (dates `YYYY-MM-DD`, `to` defaulting to `from`) that lists the done todos whose completion date in Asia/Taipei is within the inclusive range, newest first, in the same line format, rejecting a range longer than 42 days or with `from` after `to` with an error message, and answering `這段期間沒有完成的待辦。` when none match. `mytodo_completed` SHALL be offered to the main conversation and short-lived sessions and SHALL NOT be offered to coworker sessions.

#### Scenario: Completed today is visible

- **GIVEN** todo 42 started at `2026-12-08 18:24` and completed at `2026-12-09 17:29` Taiwan time
- **WHEN** `mytodo_list` is called with status `done`
- **THEN** the line for todo 42 contains `（完成 2026-12-09 17:29）`
- **AND** `mytodo_completed` with `from` `2026-12-09` lists todo 42

#### Scenario: Done list keeps the newest completions

- **GIVEN** 60 done todos with completion times
- **WHEN** `mytodo_list` is called with status `done`
- **THEN** the 50 most recently completed are listed, newest first

#### Scenario: Range too long

- **WHEN** `mytodo_completed` is called with `from` `2026-10-01` and `to` `2026-12-09`
- **THEN** it answers with an error that the range cannot exceed 42 days