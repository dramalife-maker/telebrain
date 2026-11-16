## MODIFIED Requirements

### Requirement: Calendar API

The system SHALL expose `GET /api/calendar` with inclusive `from` and `to` dates of at most 42 days under the same same-origin check. The response SHALL contain `today`, `skipped_schedules`, and `items`. Items SHALL include todos with status `open`, `doing` or `done` whose parsed date is in range, each carrying its `status`, and SHALL NOT include cancelled todos. Items SHALL also include active schedules that are not paused, with one item per local date on which they fire at or after the current instant, carrying the local time of the first firing that date. Dates before today SHALL NOT contain schedule items. A schedule whose next firing cannot be computed SHALL be omitted, logged at warning level, and counted in `skipped_schedules`. Invalid dates, `from` later than `to`, or a range above 42 days SHALL return HTTP 400. When the store is unavailable the response SHALL be HTTP 503.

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
