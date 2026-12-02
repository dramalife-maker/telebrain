## ADDED Requirements

### Requirement: Calendar places done todos on their completion date

The Calendar tool SHALL place each done todo on the local date of its completion (`completed_date` from `GET /api/todos/completed` for the shown grid range), in both the month grid and the selected date's side column, and SHALL NOT place it on its due date. A done todo without a due date SHALL also appear on its completion date. Open and doing todos SHALL stay on their due date, cancelled todos SHALL not appear, and the type filter SHALL apply to all of them. The Overview and the Calendar SHALL therefore list the same done todos for a given date.

#### Scenario: Finished early

- **GIVEN** a todo due tomorrow that was completed today
- **WHEN** the operator opens the Calendar and selects today
- **THEN** the todo appears today as done and does not appear on tomorrow

#### Scenario: Done without a due date

- **GIVEN** a todo without a due date completed today
- **WHEN** the operator selects today on the Calendar
- **THEN** the todo appears today as done and is not counted among undated todos

#### Scenario: Same as the Overview

- **GIVEN** three todos completed today with different due dates
- **WHEN** the operator compares the Overview completed area for today with today on the Calendar
- **THEN** both list the same three todos
