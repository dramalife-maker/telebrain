## ADDED Requirements

### Requirement: Completed todo API

The system SHALL expose `GET /api/todos/completed` with inclusive `from` and `to` local dates of at most 42 days under the same same-origin check as the settings API. It SHALL return `todos` with status `done` whose `completed_at`, converted to `scheduler.timezone`, falls on a date in the range, each with the same fields as `GET /api/todos` plus `completed_date` and `completed_time` in that timezone, ordered by `completed_at` descending. Cancelled todos and done todos without `completed_at` SHALL NOT be returned. Invalid dates, `from` later than `to`, or a range above 42 days SHALL return HTTP 400; an unavailable store SHALL return HTTP 503.

#### Scenario: Completion date follows the scheduler timezone

- **GIVEN** `scheduler.timezone` is `Asia/Taipei` and a todo completed at `2026-11-17T17:30:00Z`
- **WHEN** the panel requests `from=2026-11-18&to=2026-11-18`
- **THEN** the todo is returned with `completed_date` `2026-11-18` and `completed_time` `01:30`

#### Scenario: Cancelled todos are excluded

- **GIVEN** a cancelled todo updated today
- **WHEN** the panel requests today's completed todos
- **THEN** it is not returned

---
### Requirement: Completed todos on Overview

Below the selected day's todos, the Overview tool SHALL show a `已完成 <n>` group, collapsed by default, listing the todos completed on that day from `GET /api/todos/completed`, each with its display title struck through and its `completed_time`. The group SHALL be omitted when the count is zero. Unchecking a completed todo SHALL set it to `open` and move it to the open lists. Checking a todo on Overview SHALL move it into the group of the day it was completed and keep the existing undo notice. Each day in the week strip SHALL show `✓ <n>` when it has completed todos. Titles SHALL be inserted as text.

#### Scenario: See what was finished

- **GIVEN** two todos completed today and one open todo due today
- **WHEN** the Overview tool loads
- **THEN** the day column lists the open todo and a collapsed `已完成 2` group
- **AND** today's week strip cell shows `✓ 2`

#### Scenario: Completing moves the todo into the group

- **GIVEN** an open todo due today and no completed todos today
- **WHEN** the operator checks it
- **THEN** it leaves the open list and the day shows `已完成 1`

#### Scenario: Reopen from the group

- **WHEN** the operator unchecks a todo in the `已完成` group
- **THEN** the panel sends `PATCH /api/todos/{id}` with status `open` and the todo returns to the open list