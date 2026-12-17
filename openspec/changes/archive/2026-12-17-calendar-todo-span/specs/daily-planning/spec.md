## MODIFIED Requirements

### Requirement: Calendar API

The system SHALL expose `GET /api/calendar` with inclusive `from` and `to` dates of at most 42 days under the same same-origin check. The response SHALL contain `today`, `skipped_schedules`, and `items`. Items SHALL include done todos whose parsed due date is in range, and open or doing todos whose span, as defined below, has at least one date in range, each todo once, carrying its `status`; items SHALL NOT include cancelled todos.

The span of an open or doing todo SHALL be computed in Taiwan dates, with T as today, S as the start date and D as the due date:

- With S and D: the span runs from S to D, or from S to T when D is before T.
- With S and without D: the span runs from S to T when S is not after T, with `open_end` true; otherwise it is S alone.
- Without S and with D: the span is D alone.
- Without S and without D: the todo has no span and is not included.

Each todo item SHALL carry `span_start` and `span_end` (not cut to the requested range), `open_end`, `overdue_from`, and `phase`. `overdue_from` SHALL be, when D is before T, the later of S and the day after D, and null otherwise. `phase` SHALL be `in_progress` for a doing todo with S, `planned` for an open todo whose start is later than now, `should_start` for an open todo whose start is not later than now (a start without a time counts as 00:00 of its date), and `due_only` for a todo without S. A done todo item SHALL carry its due date as both `span_start` and `span_end`, `open_end` false, null `overdue_from`, and `phase` `due_only`. `date` SHALL be the due date when the todo has one and `span_start` otherwise, and `time` SHALL be the due time.

Items SHALL also include active schedules that are not paused, with one item per local date on which they fire at or after the current instant, carrying the local time of the first firing that date. Dates before today SHALL NOT contain schedule items. A schedule whose next firing cannot be computed SHALL be omitted, logged at warning level, and counted in `skipped_schedules`. Invalid dates, `from` later than `to`, or a range above 42 days SHALL return HTTP 400. When the store is unavailable the response SHALL be HTTP 503.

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

#### Scenario: Todo statuses in range

- **GIVEN** todos dated in range with statuses `open`, `doing`, `done` and `cancelled`
- **WHEN** the panel requests the calendar
- **THEN** items contain the first three with their `status`
- **AND** items do not contain the cancelled todo

#### Scenario: Paused schedule is not listed

- **GIVEN** a paused schedule that would fire tomorrow
- **WHEN** the panel requests the calendar
- **THEN** items do not contain that schedule

#### Scenario: Doing todo started early

- **GIVEN** today is 2026-12-16 and a doing todo with start `2026-12-15 17:39` and due `2026-12-18`
- **WHEN** the panel requests 2026-12-13 to 2026-12-19
- **THEN** items contain the todo once with `span_start` `2026-12-15`, `span_end` `2026-12-18`, `open_end` false, null `overdue_from`, `phase` `in_progress` and `date` `2026-12-18`

#### Scenario: Span crosses the range start

- **GIVEN** a doing todo with start `2026-11-28` and due `2026-12-03`
- **WHEN** the panel requests 2026-11-29 to 2026-12-31
- **THEN** items contain the todo with `span_start` `2026-11-28`

#### Scenario: Overdue todo extends to today

- **GIVEN** today is 2026-12-16 and a doing todo with start `2026-12-10` and due `2026-12-13`
- **WHEN** the panel requests the calendar for December
- **THEN** the todo has `span_start` `2026-12-10`, `span_end` `2026-12-16` and `overdue_from` `2026-12-14`

#### Scenario: Started after the due date

- **GIVEN** today is 2026-12-16 and a doing todo with due `2026-12-10` that was started at `2026-12-15 09:00`
- **WHEN** the panel requests the calendar for December
- **THEN** the todo has `span_start` `2026-12-15`, `span_end` `2026-12-16` and `overdue_from` `2026-12-15`

#### Scenario: Started todo without due date

- **GIVEN** today is 2026-12-16 and a doing todo with start `2026-12-14` and no due date
- **WHEN** the panel requests the calendar for December
- **THEN** the todo has `span_start` `2026-12-14`, `span_end` `2026-12-16`, `open_end` true and `date` `2026-12-14`

#### Scenario: Planned start in the future

- **GIVEN** now is `2026-12-16 10:00` and open todos A with start `2026-12-17` and due `2026-12-19`, B with start `2026-12-16 18:00` and due `2026-12-18`, and C with start `2026-12-20` and no due date
- **WHEN** the panel requests the calendar for December
- **THEN** A spans `2026-12-17` to `2026-12-19` with `phase` `planned`
- **AND** B spans `2026-12-16` to `2026-12-18` with `phase` `planned`
- **AND** C spans `2026-12-20` alone with `open_end` false

#### Scenario: Planned start has passed

- **GIVEN** now is `2026-12-16 10:00` and an open todo with start `2026-12-15` and due `2026-12-18`
- **WHEN** the panel requests the calendar for December
- **THEN** the todo has `phase` `should_start` and spans `2026-12-15` to `2026-12-18`

#### Scenario: Todo without dates is left out

- **GIVEN** an open todo without start and due dates
- **WHEN** the panel requests the calendar
- **THEN** items do not contain it

### Requirement: Month calendar

The Calendar tool SHALL show a month grid starting on Sunday whose rows are exactly the weeks the month spans, from the week containing the 1st to the week containing the last day, so a month shows four, five or six rows, and the rows SHALL share the available height evenly. The grid SHALL have previous month, next month and today controls, and a legend of the todo statuses, the in-progress span, not started, overdue and schedules. A todo whose span covers one date SHALL show on that date as a status-colored bar; a todo whose span covers two or more dates SHALL show as one bar across those dates in each week row, starting at the later of its span start and the row's first day and ending at the earlier of its span end and the row's last day, with a flat end where it continues into the previous or next row. A spanning bar SHALL use the doing color for `in_progress`, a gray color for `planned` and `should_start`, and the overdue color from `overdue_from` to its end; a bar with `open_end` SHALL end at today with an open right end; a `should_start` bar SHALL carry the text `該開始了`. Schedules SHALL show as `◷ <time> <title>`. Each date SHALL show at most as many todos and schedules as fit, counting spanning bars that cross it, and a count of further items. Within one week row a spanning bar SHALL be shown on all of its dates or on none: the number of bar lanes shown SHALL be the same for every date of the row, the smallest that fits any of them, and a bar title SHALL NOT overlap the count of further items. A spanning bar SHALL NOT take the click of a date it crosses: pressing anywhere in a date, also on the title of a bar that started earlier, SHALL select that date. Today SHALL be marked and selecting a date SHALL show in a side column the items of that date and every todo whose span covers it, each spanning todo with `M/D–M/D` of its span, or `M/D 起` when it has `open_end`. The side column SHALL also list undated todos with their count. Selecting a schedule item SHALL open that schedule in the Schedule tool. When `skipped_schedules` is above zero the page SHALL state how many schedules could not be shown. At narrower widths the grid SHALL precede the side column with reachable content.

#### Scenario: Bars show status

- **GIVEN** a date with an `open`, a `doing` and a `done` todo that each cover only that date
- **WHEN** the month is shown
- **THEN** each todo appears with the style and symbol of its status

#### Scenario: Bar spans from start to due

- **GIVEN** today is 2026-12-16 and a doing todo spanning 2026-12-15 to 2026-12-18
- **WHEN** December is shown
- **THEN** one doing-colored bar runs from 12/15 to 12/18 in the row of 12/13 to 12/19
- **AND** 12/18 shows no separate bar for the todo

#### Scenario: Bar continues into the next week

- **GIVEN** a doing todo spanning 2026-12-17 to 2026-12-22
- **WHEN** December is shown
- **THEN** one bar runs from 12/17 to 12/19 with a flat right end and another from 12/20 to 12/22 with a flat left end

#### Scenario: Should-start bar is gray and labelled

- **GIVEN** today is 2026-12-16 and an open todo with `phase` `should_start` spanning 2026-12-15 to 2026-12-18
- **WHEN** December is shown
- **THEN** its bar is gray and carries `該開始了`

#### Scenario: Planned bar has no label

- **GIVEN** an open todo with `phase` `planned` spanning 2026-12-17 to 2026-12-19
- **WHEN** December is shown
- **THEN** its bar is gray without `該開始了`

#### Scenario: Open-ended bar stops at today

- **GIVEN** today is 2026-12-16 and a doing todo spanning 2026-12-14 to 2026-12-16 with `open_end` true
- **WHEN** December is shown
- **THEN** its bar ends at 12/16 with an open right end and nothing of it appears after 12/16

#### Scenario: Overdue part is red

- **GIVEN** today is 2026-12-16 and a doing todo spanning 2026-12-10 to 2026-12-16 with `overdue_from` 2026-12-14
- **WHEN** December is shown
- **THEN** its bar is doing-colored from 12/10 to 12/13 and overdue-colored from 12/14 to 12/16

#### Scenario: Side column lists covering todos

- **GIVEN** a doing todo spanning 2026-12-15 to 2026-12-18 and a doing todo spanning 2026-12-14 to today with `open_end` true
- **WHEN** the operator selects 12/16
- **THEN** the side column lists the first with `12/15–12/18` and the second with `12/14 起`

#### Scenario: Pressing a date under a bar title selects that date

- **GIVEN** a bar spanning 2026-12-13 to 2026-12-16 whose title reaches over the next dates
- **WHEN** the operator presses the middle of 12/15 and of 12/16
- **THEN** 12/15 and then 12/16 is selected, not 12/13

#### Scenario: Bars are not cut within a week

- **GIVEN** a window of 1280 by 720 CSS pixels and a week with more bars than fit on some of its dates
- **WHEN** the month is shown
- **THEN** every bar of that week is shown on all of its dates of the week or on none of them
- **AND** no bar title overlaps `還有 n 項`

#### Scenario: Open a schedule from the calendar

- **WHEN** the operator selects a schedule item
- **THEN** the Schedule tool is active with that schedule selected

#### Scenario: Narrow window

- **WHEN** the Calendar tool is shown at a viewport width of 390 CSS pixels
- **THEN** the month grid, selected date items and Add Todo remain reachable without document-level horizontal overflow

#### Scenario: Rows follow the month

- **WHEN** a month is shown
- **THEN** the grid has as many rows as the weeks the month spans

##### Example: row count

| Month | Starts on | Days | Rows |
| ----- | --------- | ---- | ---- |
| 2026-02 | Sunday | 28 | 4 |
| 2026-12 | Tuesday | 31 | 5 |
| 2026-08 | Saturday | 31 | 6 |

### Requirement: Calendar places done todos on their completion date

The Calendar tool SHALL place each done todo on the local date of its completion (`completed_date` from `GET /api/todos/completed` for the shown grid range), in both the month grid and the selected date's side column, and SHALL NOT place it on its due date or its span. A done todo without a due date SHALL also appear on its completion date. Open and doing todos SHALL be placed by their span as "Month calendar" says, cancelled todos SHALL not appear, and the type filter SHALL apply to all of them. The Overview and the Calendar SHALL therefore list the same done todos for a given date.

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

#### Scenario: Done todo loses its bar

- **GIVEN** a todo that started on 2026-12-14, was due 2026-12-18 and was completed on 2026-12-16
- **WHEN** December is shown
- **THEN** it appears only on 12/16 as done, with no bar from 12/14
