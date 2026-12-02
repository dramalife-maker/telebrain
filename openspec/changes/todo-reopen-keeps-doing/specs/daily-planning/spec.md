## MODIFIED Requirements

### Requirement: Todo status controls

A `doing` todo SHALL count as not finished everywhere an `open` todo does. On the Calendar tool the status control of a todo SHALL cycle through `open`, `doing` and `done` in that order, then back to `open`. On the Overview tool a checkbox SHALL set `done` when checked; when unchecked it SHALL set `doing` if the todo has a start that is not later than now (a start without a time counts as 00:00 of its date) and `open` otherwise, and a `doing` todo SHALL show `◐` before its title. Reopening a todo as `doing` SHALL keep its start. A failed status change SHALL keep the previous status and show an error. A todo that is not done and whose date is before today SHALL use the overdue style and keep its status symbol.

#### Scenario: Cycle status

- **GIVEN** an `open` todo on the selected day
- **WHEN** the operator selects its status control three times
- **THEN** its status becomes `doing`, then `done`, then `open`

#### Scenario: Overdue doing todo

- **GIVEN** today is `2026-11-07` and a `doing` todo is dated `2026-11-05`
- **WHEN** the Overview tool loads
- **THEN** the todo appears in the Overdue column with `◐`

#### Scenario: Failed status change

- **WHEN** the operator changes a status and the request fails
- **THEN** the previous status remains and an error is visible

#### Scenario: Unchecking a started todo resumes it

- **GIVEN** a `done` todo whose start is one hour ago
- **WHEN** the operator unchecks it on Overview
- **THEN** the panel sends status `doing`, the todo shows `◐` and its start is unchanged

#### Scenario: Unchecking a todo without a past start reopens it

- **GIVEN** a `done` todo without a start and another `done` todo whose start is tomorrow
- **WHEN** the operator unchecks each on Overview
- **THEN** both become `open`

### Requirement: Completed todos on Overview

Below the selected day's todos, the Overview tool SHALL show a `已完成 <n>` group, collapsed by default, listing the todos completed on that day from `GET /api/todos/completed`, each with its display title struck through and its `completed_time`. The group SHALL be omitted when the count is zero. Unchecking a completed todo SHALL set it to `doing` or `open` by the rule of the Overview checkbox and move it to the open lists. Checking a todo on Overview SHALL move it into the group of the day it was completed and keep the existing undo notice. Each day in the week strip SHALL show `✓ <n>` when it has completed todos. Titles SHALL be inserted as text.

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

- **GIVEN** a todo in the `已完成` group without a start
- **WHEN** the operator unchecks it
- **THEN** the panel sends `PATCH /api/todos/{id}` with status `open` and the todo returns to the open list
