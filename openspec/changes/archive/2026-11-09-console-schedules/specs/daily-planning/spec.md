## MODIFIED Requirements

### Requirement: Month calendar

The Calendar tool SHALL show a month grid of six weeks starting on Sunday, with previous month, next month and today controls, and a legend of the todo statuses, overdue and schedules. Each date SHALL show its todos as status-colored bars and its schedules as `◷ <time> <title>`, and a count of further items when they do not fit. Today SHALL be marked and selecting a date SHALL show that date's items in a side column. The side column SHALL also list undated todos with their count. Selecting a schedule item SHALL open that schedule in the Schedule tool. When `skipped_schedules` is above zero the page SHALL state how many schedules could not be shown. At narrower widths the grid SHALL precede the side column with reachable content.

#### Scenario: Bars show status

- **GIVEN** a date with an `open`, a `doing` and a `done` todo
- **WHEN** the month is shown
- **THEN** each todo appears with the style and symbol of its status

#### Scenario: Open a schedule from the calendar

- **WHEN** the operator selects a schedule item
- **THEN** the Schedule tool is active with that schedule selected

#### Scenario: Narrow window

- **WHEN** the Calendar tool is shown at a viewport width of 390 CSS pixels
- **THEN** the month grid, selected date items and Add Todo remain reachable without document-level horizontal overflow
