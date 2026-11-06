# daily-planning Specification

## Purpose

Defines the daily planning surfaces of the telebrain control panel: the today list, month calendar, active agent work, and the local HTTP API behind them. It lets the operator see and act on personal todos and upcoming schedules from the desktop while Telegram remains available away from it.

## Requirements

### Requirement: Todo list API

The system SHALL expose `GET /api/todos` on the loopback listener under the same same-origin check as the settings API. The response SHALL contain `today` and `timezone` derived from `scheduler.timezone`, the open todos limited to 500 rows with `truncated` true when more exist, and `external_destination`. Each todo SHALL contain `id`, `content`, `status`, the raw `due_at`, and parsed `due_date` and `due_time`. A `due_at` that matches neither `YYYY-MM-DD` nor `YYYY-MM-DD HH:MM` SHALL produce null `due_date` and `due_time`. `external_destination` SHALL be the configured destination name when the inbox todo destination is external, and null otherwise. When the store is unavailable the response SHALL be HTTP 503 with `ok` false.

#### Scenario: Open todos with parsed dates

- **GIVEN** an open todo with `due_at` of `2026-11-06 09:00`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** the todo has `due_date` of `2026-11-06` and `due_time` of `09:00`

#### Scenario: Unparseable due_at

- **GIVEN** an open todo with `due_at` of `next Friday`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** `due_at` is `next Friday`
- **AND** `due_date` and `due_time` are null

#### Scenario: Today follows the scheduler timezone

- **GIVEN** `scheduler.timezone` is `Asia/Taipei`
- **AND** the current instant is `2026-11-05T17:00:00Z`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** `today` is `2026-11-06`

#### Scenario: External destination is reported

- **GIVEN** the inbox todo destination is external with name `notion`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** `external_destination` is `notion`


<!-- @trace
source: daily-planning
updated: 2026-11-06
code:
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - scripts/test-control-panel.cjs
  - src/schedules.rs
-->

---
### Requirement: Todo write API

The system SHALL expose `POST /api/todos` accepting `content` and an optional `due_at`, and `PATCH /api/todos/{id}` accepting `status` of `open`, `done` or `cancelled`, under the same same-origin check. POST SHALL trim `content`, SHALL return HTTP 201 with the new `id`, and SHALL return HTTP 400 when `content` is blank or `due_at` is present and is neither `YYYY-MM-DD` nor `YYYY-MM-DD HH:MM` of a real date. PATCH SHALL return HTTP 200 when the todo already has the requested status, HTTP 400 for an invalid status, and HTTP 404 when the todo does not exist. When the store is unavailable both SHALL return HTTP 503.

#### Scenario: Add a dated todo

- **WHEN** the panel posts content `買牛奶` with `due_at` of `2026-11-07`
- **THEN** the response is HTTP 201 with an `id`
- **AND** `GET /api/todos` includes that todo with `due_date` of `2026-11-07`

#### Scenario: Reject an invalid date

- **WHEN** the panel posts content `買牛奶` with `due_at` of `2026-13-40`
- **THEN** the response is HTTP 400
- **AND** no todo is created

#### Scenario: Repeat completion is harmless

- **GIVEN** a todo is already `done`
- **WHEN** the panel patches it to `done`
- **THEN** the response is HTTP 200

#### Scenario: Missing todo

- **WHEN** the panel patches a todo id that does not exist
- **THEN** the response is HTTP 404


<!-- @trace
source: daily-planning
updated: 2026-11-06
code:
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - scripts/test-control-panel.cjs
  - src/schedules.rs
-->

---
### Requirement: Calendar API

The system SHALL expose `GET /api/calendar` with inclusive `from` and `to` dates of at most 42 days under the same same-origin check. The response SHALL contain `today`, `skipped_schedules`, and `items`. Items SHALL include open todos whose parsed date is in range, and active schedules with one item per local date on which they fire at or after the current instant, carrying the local time of the first firing that date. Dates before today SHALL NOT contain schedule items. A schedule whose next firing cannot be computed SHALL be omitted, logged at warning level, and counted in `skipped_schedules`. Invalid dates, `from` later than `to`, or a range above 42 days SHALL return HTTP 400. When the store is unavailable the response SHALL be HTTP 503.

#### Scenario: Recurring schedule expands to firing dates

- **GIVEN** an active schedule firing at 07:00 local time on Monday to Friday
- **WHEN** the panel requests a range covering Friday to Monday
- **THEN** items contain that schedule on Friday and Monday
- **AND** items do not contain it on Saturday or Sunday

#### Scenario: Frequent schedule stays one item per day

- **GIVEN** an active schedule firing every minute
- **WHEN** the panel requests a 42-day range starting today
- **THEN** items contain at most 42 entries for that schedule

#### Scenario: Range limit

- **WHEN** the panel requests a range of 43 days
- **THEN** the response is HTTP 400

#### Scenario: Broken schedule does not fail the calendar

- **GIVEN** one active schedule has an unparsable cron and another is valid
- **WHEN** the panel requests the calendar
- **THEN** the response is HTTP 200 with the valid schedule's items
- **AND** `skipped_schedules` is 1


<!-- @trace
source: daily-planning
updated: 2026-11-06
code:
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - scripts/test-control-panel.cjs
  - src/schedules.rs
-->

---
### Requirement: Active agent work API

The system SHALL expose `GET /api/followups` under the same same-origin check, returning only `active` followups with `id`, `title`, `attempt_count`, and `next_run` converted to `scheduler.timezone` in `YYYY-MM-DD HH:MM`. When the store is unavailable the response SHALL be HTTP 503.

#### Scenario: Only active followups

- **GIVEN** one `active` and one `done` followup
- **WHEN** the panel requests `GET /api/followups`
- **THEN** only the active followup is returned


<!-- @trace
source: daily-planning
updated: 2026-11-06
code:
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - scripts/test-control-panel.cjs
  - src/schedules.rs
-->

---
### Requirement: Today list on Overview

The Overview tool SHALL show open todos grouped as Overdue, Today, and Undated. The Undated group SHALL be collapsed by default and SHALL show its count. Todos with an unparseable `due_at` SHALL appear in Undated with the raw text visible. Each row SHALL offer Done and Cancel. After either action the row SHALL stay visible with an Undo control until the list next reloads. When `external_destination` is non-null the list SHALL state where inbox items are sent. An empty Overdue and Today SHALL show a message that nothing is due today.

#### Scenario: Grouping

- **GIVEN** today is `2026-11-06`
- **AND** open todos are due `2026-11-05`, due `2026-11-06`, and undated
- **WHEN** the Overview tool loads
- **THEN** they appear under Overdue, Today and Undated respectively
- **AND** the Undated group is collapsed

#### Scenario: Undo a completion

- **WHEN** the operator selects Done on a todo
- **THEN** the todo becomes `done` and its row shows Undo
- **WHEN** the operator selects Undo
- **THEN** the todo becomes `open`

#### Scenario: Failed action keeps state

- **WHEN** the operator selects Done and the request fails
- **THEN** an error is visible
- **AND** the row remains an open todo


<!-- @trace
source: daily-planning
updated: 2026-11-06
code:
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - scripts/test-control-panel.cjs
  - src/schedules.rs
-->

---
### Requirement: Add todo from the page

The Overview and Calendar tools SHALL show an Add Todo page action in the top bar that reveals an initially hidden inline add form and moves focus to its content input. The form SHALL include content, an optional date defaulting to the selected date, and a close control that preserves the draft. Reopening a nonempty draft SHALL preserve its date. On success the form SHALL clear its content and the list SHALL update. On failure the form SHALL remain open, input SHALL remain and the API error SHALL be visible.

#### Scenario: Add for a selected day

- **GIVEN** the operator selected `2026-11-10` in the calendar
- **WHEN** the operator selects Add Todo and submits content `繳費`
- **THEN** a todo with `due_at` of `2026-11-10` is created
- **AND** it appears under that date


<!-- @trace
source: daily-planning
updated: 2026-11-06
code:
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - scripts/test-control-panel.cjs
  - src/schedules.rs
-->

---
### Requirement: Month calendar

The Overview and Calendar tools SHALL show a large month grid of six weeks starting on Sunday, with previous month, next month and today controls. At viewport widths of at least 960 CSS pixels the month grid SHALL appear on the left and the today or selected-day list on the right. The grid SHALL use available viewport height with date targets at least 44 CSS pixels tall; long lists SHALL scroll within the right pane without increasing calendar height. Overview runtime status SHALL appear as a compact summary. At narrower widths the calendar SHALL precede the list in a single column with reachable content. Each date SHALL indicate its todos and schedules, today SHALL be marked, and selecting a date SHALL show that date's items. On Overview, selecting a date SHALL switch the list to that date with a control to return to today. The Calendar tool SHALL also list undated todos in an initially collapsed group showing its count. Selecting a schedule item SHALL open the existing schedule drawer. When `skipped_schedules` is above zero the page SHALL state how many schedules could not be shown.

#### Scenario: Desktop planning without page scrolling

- **GIVEN** a viewport of 1440 by 900 or 1024 by 768 CSS pixels and a long today list
- **WHEN** the operator opens Overview or Calendar
- **THEN** all six calendar weeks are visible beside the day list
- **AND** the day list scrolls independently without enlarging the calendar

#### Scenario: Reopen a draft

- **GIVEN** the operator has entered content and a date in the add form
- **WHEN** the operator closes the form, selects another calendar day and reopens the form
- **THEN** its content and date remain unchanged

#### Scenario: Select a date on Overview

- **WHEN** the operator selects `2026-11-10` in the compact calendar
- **THEN** the list shows the todos and schedules of `2026-11-10`
- **AND** a control returns the list to today

#### Scenario: Open a schedule from the calendar

- **WHEN** the operator selects a schedule item
- **THEN** the schedule drawer opens for that schedule

#### Scenario: Narrow window

- **WHEN** the Calendar tool is shown at a viewport width of 390 CSS pixels
- **THEN** the month grid, selected date items and Add Todo remain reachable without document-level horizontal overflow


<!-- @trace
source: daily-planning
updated: 2026-11-06
code:
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - scripts/test-control-panel.cjs
  - src/schedules.rs
-->

---
### Requirement: Active agent work on Overview

The Overview tool SHALL show active followups read-only with title, next run time and attempt count. No active followups SHALL show a message that no agent work is in progress.

#### Scenario: No active work

- **GIVEN** no followup is active
- **WHEN** the Overview tool loads
- **THEN** the section states that no agent work is in progress

<!-- @trace
source: daily-planning
updated: 2026-11-06
code:
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - scripts/test-control-panel.cjs
  - src/schedules.rs
-->