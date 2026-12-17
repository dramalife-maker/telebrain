# daily-planning Specification

## Purpose

Defines the daily planning surfaces of the telebrain control panel: the today list, month calendar, active agent work, and the local HTTP API behind them. It lets the operator see and act on personal todos and upcoming schedules from the desktop while Telegram remains available away from it.

## Requirements

### Requirement: Todo list API

The system SHALL expose `GET /api/todos` on the loopback listener under the same same-origin check as the settings API. The response SHALL contain `today` and `timezone` derived from Taiwan time (`Asia/Taipei`), and the todos with status `open` or `doing` limited to 500 rows with `truncated` true when more exist. The response SHALL NOT contain `external_destination`. Each todo SHALL contain `id`, `title` (null when empty), `content`, `status`, the raw `due_at`, parsed `due_date` and `due_time`, the raw `start_at`, parsed `start_date` and `start_time`, `type` as `{ id, name }` or null, `completed_at`, `source_type` and `source`. A `due_at` or `start_at` that matches neither `YYYY-MM-DD` nor `YYYY-MM-DD HH:MM` SHALL produce null parsed date and time for that field. When the store is unavailable the response SHALL be HTTP 503 with `ok` false.

#### Scenario: Open todos with parsed dates

- **GIVEN** an open todo with `due_at` of `2026-11-06 09:00`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** the todo has `due_date` of `2026-11-06` and `due_time` of `09:00`

#### Scenario: Unparseable due_at

- **GIVEN** an open todo with `due_at` of `next Friday`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** `due_at` is `next Friday`
- **AND** `due_date` and `due_time` are null

#### Scenario: Today follows Taiwan time

- **GIVEN** the current instant is `2026-11-05T17:00:00Z`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** `today` is `2026-11-06`

#### Scenario: No external destination field

- **WHEN** the panel requests `GET /api/todos`
- **THEN** the response has no `external_destination` field

#### Scenario: Doing todos stay in the list

- **GIVEN** a todo with status `doing`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** the todo is included with `status` of `doing`

#### Scenario: New fields are returned

- **GIVEN** an open todo with title `報價單`, type `工作`, and `start_at` `2026-11-20`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** the todo has `title` `報價單`, `type.name` `工作`, `start_date` `2026-11-20` and null `start_time`


<!-- @trace
source: remove-inbox-todo-destination
updated: 2026-11-27
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/common/query/get_settings.go
  - application/settings/command/save_config.go
  - application/todo/dto/dto.go
  - application/todo/query/list_todos.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1795687700_drop_inbox_todo_destination.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/inbox.go
  - controllers/todo/dto/dto.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/go-inbox-db.md
  - docs/design/implementation-gap.md
  - domain/settings/config.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/inbox/mcpsink.go
  - services/inbox/sink.go
  - views/index.html
  - views/js/planning/calendar.js
  - views/js/planning/todos.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/todo/unit_test/query/query_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/inbox_todo_destination_test.go
  - controllers/settings/controller_test.go
  - controllers/todo/controller_test.go
  - database/repository/settings_test.go
  - domain/settings/config_test.go
  - services/inbox/mcpsink_test.go
  - services/inbox/sink_test.go
-->

---
### Requirement: Todo write API

The system SHALL expose `POST /api/todos` accepting `title`, optional `content`, optional `type_id`, optional `start_at` and optional `due_at`, and `PATCH /api/todos/{id}` accepting any of `status` (`open`, `doing`, `done` or `cancelled`), `title`, `content`, `type_id`, `start_at` and `due_at`, under the same same-origin check. POST without `title` but with non-blank `content` SHALL treat `content` as the title and store an empty body. POST SHALL trim the title, SHALL record source `manual`, and SHALL return HTTP 201 with the new `id`. In PATCH an omitted field SHALL stay unchanged and `null` or an empty string SHALL clear `content`, `type_id`, `start_at` or `due_at`. Both SHALL return HTTP 400 with `error` when the title is blank or longer than 200 characters, `type_id` does not exist, a date is neither `YYYY-MM-DD` nor `YYYY-MM-DD HH:MM` of a real date, `start_at` is later than `due_at`, or `status` is invalid. PATCH SHALL return HTTP 200 when the todo already has the requested values, and HTTP 404 when the todo does not exist. When the store is unavailable both SHALL return HTTP 503.

#### Scenario: Add a dated todo

- **WHEN** the panel posts title `買牛奶` with `due_at` of `2026-11-07`
- **THEN** the response is HTTP 201 with an `id`
- **AND** `GET /api/todos` includes that todo with `due_date` of `2026-11-07`

#### Scenario: Legacy content-only post

- **WHEN** the panel posts only content `買牛奶`
- **THEN** the new todo has title `買牛奶` and an empty `content`

#### Scenario: Reject an invalid date

- **WHEN** the panel posts title `買牛奶` with `due_at` of `2026-13-40`
- **THEN** the response is HTTP 400
- **AND** no todo is created

#### Scenario: Repeat completion is harmless

- **GIVEN** a todo is already `done`
- **WHEN** the panel patches it to `done`
- **THEN** the response is HTTP 200

#### Scenario: Missing todo

- **WHEN** the panel patches a todo id that does not exist
- **THEN** the response is HTTP 404

#### Scenario: Edit fields and clear the due date

- **GIVEN** a todo with due date `2026-11-07`
- **WHEN** the panel patches it with title `買豆漿` and `due_at` null
- **THEN** the todo has title `買豆漿` and no due date, and its status is unchanged

#### Scenario: Unknown type

- **WHEN** the panel patches a todo with a `type_id` that does not exist
- **THEN** the response is HTTP 400 and the todo is unchanged


<!-- @trace
source: todo-fields
updated: 2026-11-17
code:
  - src/db/store.rs
  - src/brain.rs
  - src/db/userdata.rs
  - src/mcp/tools.rs
  - src/inbox/sink.rs
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/db/schema.sql
-->

---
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


<!-- @trace
source: calendar-todo-span
updated: 2026-12-17
code:
  - application/calendar/query/calendar.go
  - controllers/calendar/controller.go
  - domain/todo/span.go
  - domain/todo/when.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/calendar.js
  - views/js/shared/date.js
  - views/js/shared/todo-store.js
  - views/mini/calendar.js
  - views/mini/mini.css
tests:
  - application/calendar/unit_test/query/calendar_test.go
  - application/todo/unit_test/command/update_todo_test.go
  - contract-tests/console_api_batch11_test.go
  - controllers/calendar/controller_test.go
  - domain/todo/span_test.go
  - domain/todo/when_test.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
-->

---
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


<!-- @trace
source: 03-schedule-agent-projects
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/followup/command/followup.go
  - application/followup/query/followup.go
  - application/followup/unit_test/fake/fake.go
  - application/project/query/project.go
  - application/schedule/command/schedule.go
  - application/schedule/query/schedule.go
  - application/schedule/settings.go
  - application/schedule/unit_test/fake/fake.go
  - application/scheduledraft/scheduledraft.go
  - cmd/rdbms/migrate/files/1796316000_drop_schedule_project.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/schedule.go
  - controllers/followup/controller.go
  - controllers/schedule/controller.go
  - controllers/schedule/dto/dto.go
  - controllers/scheduledraft/controller.go
  - controllers/selfupdate/controller.go
  - controllers/status/controller.go
  - database/models/followup.go
  - database/models/schedule.go
  - database/repository/followup.go
  - database/repository/schedule.go
  - database/repository/update_preferences.go
  - docs/design/frontend.md
  - domain/agent/agent.go
  - domain/followup/followup.go
  - domain/permission/permission.go
  - domain/schedule/schedule.go
  - domain/scheduledraft/scheduledraft.go
  - domain/settings/registry.go
  - domain/settings/update.go
  - main.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/acp/ask.go
  - services/agent/acp/backend.go
  - services/brain/brain.go
  - services/brain/config_files.go
  - services/brain/gate.go
  - services/conversation/service.go
  - services/desktop/selfupdate/busy.go
  - services/desktop/selfupdate/cleanup.go
  - services/desktop/selfupdate/endpoint.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/manager.go
  - services/desktop/selfupdate/previous.go
  - services/desktop/selfupdate/schedule.go
  - services/desktop/selfupdate/source.go
  - services/desktop/shell_windows.go
  - services/events/sources.go
  - services/mcp/followup_tools.go
  - services/mcp/schedule_tools.go
  - services/mcp/server.go
  - services/scheduler/activity.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/gate.go
  - services/scheduler/scheduler.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/updates.js
  - views/js/shell/status.js
  - views/js/shell/url.js
tests:
  - application/followup/unit_test/command/command_test.go
  - application/project/unit_test/query/query_test.go
  - application/schedule/unit_test/command/command_test.go
  - application/schedule/unit_test/command/target_guard_test.go
  - application/scheduledraft/unit_test/draft_test.go
  - contract-tests/batch11_helpers_test.go
  - contract-tests/console_api_batch11_test.go
  - controllers/followup/controller_test.go
  - controllers/schedule/controller_test.go
  - controllers/scheduledraft/controller_test.go
  - controllers/selfupdate/controller_test.go
  - database/repository/followup_test.go
  - database/repository/schedule_test.go
  - database/repository/update_preferences_test.go
  - domain/permission/permission_test.go
  - domain/schedule/schedule_test.go
  - domain/scheduledraft/scheduledraft_test.go
  - domain/settings/registry_test.go
  - services/agent/acp/ask_internal_test.go
  - services/brain/home_gate_test.go
  - services/brain/working_test.go
  - services/desktop/selfupdate/busy_test.go
  - services/desktop/selfupdate/cleanup_test.go
  - services/desktop/selfupdate/export_test.go
  - services/desktop/selfupdate/fixture_test.go
  - services/desktop/selfupdate/manager_test.go
  - services/desktop/selfupdate/previous_test.go
  - services/desktop/selfupdate/schedule_test.go
  - services/events/sources_test.go
  - services/mcp/followup_tools_test.go
  - services/mcp/no_project_test.go
  - services/mcp/schedule_tools_test.go
  - services/mcp/short_lived_test.go
  - services/scheduler/activity_test.go
  - services/scheduler/config_files_test.go
  - services/scheduler/followup_test.go
  - services/scheduler/scheduler_test.go
  - services/scheduler/unattended_test.go
-->

---
### Requirement: Today list on Overview

The Overview tool SHALL show todos with status `open` or `doing` in columns for Overdue, the selected day, and Undated, with Active agent work in a side column. The Undated column SHALL be collapsed by default and SHALL show its count and a short preview. Todos with an unparseable `due_at` SHALL appear in Undated with the raw text visible. The day column SHALL include that day's schedules. The page SHALL NOT show a note about where inbox items are sent. A day with no todos and no schedules SHALL show a message that the day is empty. When the mode is `setup` and the reason is non-empty, the Overview tool SHALL show that reason at the top of the page.

#### Scenario: Grouping

- **GIVEN** today is `2026-11-06`
- **AND** open todos are due `2026-11-05`, due `2026-11-06`, and undated
- **WHEN** the Overview tool loads
- **THEN** they appear under Overdue, today and Undated respectively
- **AND** the Undated column is collapsed

#### Scenario: Setup reason

- **GIVEN** the mode is `setup` with a non-empty reason
- **WHEN** the Overview tool is visible
- **THEN** the reason is shown at the top of the page


<!-- @trace
source: remove-inbox-todo-destination
updated: 2026-11-27
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/common/query/get_settings.go
  - application/settings/command/save_config.go
  - application/todo/dto/dto.go
  - application/todo/query/list_todos.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1795687700_drop_inbox_todo_destination.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/inbox.go
  - controllers/todo/dto/dto.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/go-inbox-db.md
  - docs/design/implementation-gap.md
  - domain/settings/config.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/inbox/mcpsink.go
  - services/inbox/sink.go
  - views/index.html
  - views/js/planning/calendar.js
  - views/js/planning/todos.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/todo/unit_test/query/query_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/inbox_todo_destination_test.go
  - controllers/settings/controller_test.go
  - controllers/todo/controller_test.go
  - database/repository/settings_test.go
  - domain/settings/config_test.go
  - services/inbox/mcpsink_test.go
  - services/inbox/sink_test.go
-->

---
### Requirement: Add todo from the page

The Overview and Calendar tools SHALL add todos through the quick add card and the inline day input. The page action row SHALL NOT show an Add Todo control on those tools.

#### Scenario: Add for a selected day

- **GIVEN** the operator selected `2026-11-10` in the calendar
- **WHEN** the operator opens quick add and submits content `繳費`
- **THEN** a todo with `due_at` of `2026-11-10` is created
- **AND** it appears under that date


<!-- @trace
source: console-overview-calendar
updated: 2026-11-07
code:
  - src/db/schema.sql
  - src/db/userdata.rs
  - src/static/index.html
  - src/static/js/shell/status.js
  - src/static/js/planning/overview.js
  - src/db/store.rs
  - src/static/css/pages.css
  - src/static/js/shell/nav.js
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/static/css/tokens.css
  - src/settings/tests.rs
  - docs/design/implementation-gap.md
  - scripts/test-control-panel.cjs
  - src/static/js/planning/calendar.js
  - src/static/js/planning/date.js
  - docs/design/frontend.md
  - src/static/js/planning/todos.js
-->

---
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


<!-- @trace
source: calendar-todo-span
updated: 2026-12-17
code:
  - application/calendar/query/calendar.go
  - controllers/calendar/controller.go
  - domain/todo/span.go
  - domain/todo/when.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/calendar.js
  - views/js/shared/date.js
  - views/js/shared/todo-store.js
  - views/mini/calendar.js
  - views/mini/mini.css
tests:
  - application/calendar/unit_test/query/calendar_test.go
  - application/todo/unit_test/command/update_todo_test.go
  - contract-tests/console_api_batch11_test.go
  - controllers/calendar/controller_test.go
  - domain/todo/span_test.go
  - domain/todo/when_test.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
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

---
### Requirement: Overview week strip

The Overview tool SHALL show the seven days of the current week from Monday to Sunday above the todo columns. Each day SHALL show its weekday, date, a count of open todos and schedules, and a preview of its first item, and today SHALL be marked. Selecting a day SHALL switch the day column to that date. While a day other than today is selected, the Overdue column SHALL be hidden and a control SHALL return to today. A link SHALL open the Calendar tool.

#### Scenario: Select another day

- **GIVEN** today is Saturday `2026-11-07`
- **WHEN** the operator selects Wednesday `2026-11-04`
- **THEN** the day column shows the items of `2026-11-04`
- **AND** the Overdue column is hidden
- **AND** a control returns to today

#### Scenario: Week starts on Monday

- **GIVEN** today is Sunday `2026-11-08`
- **WHEN** the Overview tool loads
- **THEN** the first day is Monday `2026-11-02` and the last day is `2026-11-08`


<!-- @trace
source: console-overview-calendar
updated: 2026-11-07
code:
  - src/db/schema.sql
  - src/db/userdata.rs
  - src/static/index.html
  - src/static/js/shell/status.js
  - src/static/js/planning/overview.js
  - src/db/store.rs
  - src/static/css/pages.css
  - src/static/js/shell/nav.js
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/static/css/tokens.css
  - src/settings/tests.rs
  - docs/design/implementation-gap.md
  - scripts/test-control-panel.cjs
  - src/static/js/planning/calendar.js
  - src/static/js/planning/date.js
  - docs/design/frontend.md
  - src/static/js/planning/todos.js
-->

---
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


<!-- @trace
source: todo-reopen-keeps-doing
updated: 2026-12-02
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/js/planning/overview.js
  - views/js/planning/todos.js
-->

---
### Requirement: Undoable todo actions

Completing a todo, cancelling a todo and quick adding a todo SHALL show a notice with an Undo control for about 6 seconds. Undo SHALL restore the status held before the action; for a quick add it SHALL set the new todo to `cancelled`. Only the latest notice SHALL be shown. A failed Undo SHALL show an error and keep the current status. Each todo row SHALL offer a Cancel control without a confirmation dialog, visible on hover or keyboard focus and always visible on devices without hover.

#### Scenario: Undo restores doing

- **GIVEN** a `doing` todo
- **WHEN** the operator completes it and selects Undo
- **THEN** the todo status is `doing`

#### Scenario: Notice expires

- **WHEN** the operator completes a todo and does not select Undo
- **THEN** the notice disappears after about 6 seconds
- **AND** the todo stays `done`


<!-- @trace
source: console-overview-calendar
updated: 2026-11-07
code:
  - src/db/schema.sql
  - src/db/userdata.rs
  - src/static/index.html
  - src/static/js/shell/status.js
  - src/static/js/planning/overview.js
  - src/db/store.rs
  - src/static/css/pages.css
  - src/static/js/shell/nav.js
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/static/css/tokens.css
  - src/settings/tests.rs
  - docs/design/implementation-gap.md
  - scripts/test-control-panel.cjs
  - src/static/js/planning/calendar.js
  - src/static/js/planning/date.js
  - docs/design/frontend.md
  - src/static/js/planning/todos.js
-->

---
### Requirement: Quick add todo

The Overview and Calendar tools SHALL show an Add Todo button at the bottom right above the runtime info label. It SHALL open a card with a form: a single-line title; a status choice of 未開始 or 進行中 (default 未開始) on the left and a type list (same options as the todo editor, default 一般) on the right; an optional start date-time and a due date that defaults to the selected day and may be cleared; an optional content area ten lines high; and Cancel and Add buttons. Add SHALL be disabled while the title is blank. Ctrl+Enter (Cmd+Enter on macOS) SHALL submit from any field, Enter SHALL NOT submit, and Escape SHALL close the card. Submitting SHALL send `title`, `content`, `status`, the type, `start_at` and `due_at` as entered. Closing SHALL keep the draft. On failure the card SHALL remain open, input SHALL remain and the API error SHALL be visible. When the chosen type defines params, the todo editor SHALL open for the new todo after it is created. Each day list SHALL also accept a new todo for that day from an inline input submitted with Enter, sent as `title`.

#### Scenario: Form submits all fields

- **WHEN** the operator types title `報價單`, chooses 進行中, keeps type 一般, keeps the due date, types content `記得附上運費` and presses Ctrl+Enter
- **THEN** the panel posts `title` `報價單`, `status` `doing`, `due_at` of the selected day and `content` `記得附上運費`

#### Scenario: Enter does not submit

- **WHEN** the operator presses Enter in the title field
- **THEN** nothing is posted

#### Scenario: Failure keeps the draft

- **GIVEN** posting a todo returns HTTP 400 with `error`
- **WHEN** the operator submits the quick add card
- **THEN** the card stays open with the typed fields and shows the error

#### Scenario: Type with params opens the editor

- **WHEN** the operator adds a todo whose type defines params
- **THEN** the todo editor opens for the new todo


<!-- @trace
source: quick-add-form
updated: 2026-12-11
code:
  - CHANGELOG.md
  - application/todo/command/create_todo.go
  - application/todo/dto/dto.go
  - application/todo/unit_test/fake/fake.go
  - controllers/todo/controller.go
  - controllers/todo/dto/dto.go
  - database/repository/todo.go
  - domain/todo/repository.go
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/planning/calendar.js
  - views/js/planning/todos.js
tests:
  - application/todo/unit_test/command/create_todo_test.go
  - controllers/todo/controller_test.go
  - database/repository/todo_test.go
-->

---
### Requirement: Inbox entry on Overview

The Overview side column SHALL show, above the active agent work, an inbox section titled `收件匣` with the line `<n> 個待確認 · <m> 則建議` counting only items that are not expired, and a link `<pending_count> →` that opens the Inbox tool. When `pending_count` is 0 the line SHALL read `都處理完了` and the link SHALL still open the Inbox tool. When the inbox is not enabled the section SHALL be hidden. When reading the inbox fails the section SHALL show `無法載入收件匣` without affecting the rest of the Overview. The section SHALL use the same `GET /api/inbox` result as the navigation badge and SHALL NOT send its own request.

#### Scenario: Pending items

- **GIVEN** `GET /api/inbox` returns 3 pending candidates, 1 pending advice and 1 expired candidate with `pending_count` 4
- **WHEN** the Overview tool is shown
- **THEN** the section reads `3 個待確認 · 1 則建議` with the link `4 →`

#### Scenario: Open the inbox

- **WHEN** the operator selects the link
- **THEN** the Inbox tool is active

#### Scenario: Inbox disabled

- **GIVEN** `GET /api/inbox` returns `enabled: false`
- **WHEN** the Overview tool is shown
- **THEN** no inbox section is visible

---
### Requirement: Todo row details

Every todo row on the Overview and Calendar tools SHALL show the todo's display title, its type name as a label when it has a type, and `M/D 開始` when it has a `start_date`, with ` HH:MM` appended when it has a `start_time`. The title SHALL be inserted as text. A row whose todo has a non-empty `content` SHALL show a body indicator. The start label SHALL NOT change the row's position, group or order.

#### Scenario: Row shows type and start

- **GIVEN** an open todo with title `報價單`, type `工作` and `start_at` `2026-11-20 14:00`
- **WHEN** the Calendar tool shows its day
- **THEN** the row shows `報價單`, the label `工作` and `11/20 14:00 開始`

#### Scenario: Legacy todo row

- **GIVEN** a todo with no title and content `買牛奶`
- **WHEN** it is listed
- **THEN** the row shows `買牛奶`


<!-- @trace
source: console-todo-editor
updated: 2026-11-17
code:
  - src/static/js/planning/todos.js
  - src/static/js/settings/actions.js
  - src/static/js/planning/overview.js
  - src/static/index.html
  - src/static/js/planning/calendar.js
  - src/static/js/shell/page-state.js
  - scripts/test-control-panel.cjs
  - src/static/css/pages.css
-->

---
### Requirement: Todo editor dialog

Selecting a todo's title on the Overview or Calendar tool SHALL open a modal dialog titled `編輯待辦` without changing the todo's status. The dialog SHALL be laid out in two columns, falling back to one column (the right column below the left) when the viewport is narrower than 760 px. The left column SHALL contain, from top to bottom: a required title field; a status control of four segments `未開始`, `進行中`, `完成`, `取消` with the todo's status selected; a status line — for a doing todo `◐ <start> 開始・已進行 <duration>`, for a done todo `✓ <completed> 完成・從開始到完成 <duration>`, omitting the whole line when the needed start or completion time is missing or when the selected segment differs from the stored status, and no line for other statuses; a time group with one date-time field for the start and one date field for the due date, with the hint `改成「進行中」時，若沒填開始，會自動填入當下時間`; and a content group with a multi-line content field. The right column SHALL contain, from top to bottom: a type select listing `無類型` followed by the types from `GET /api/todo-types` in order; the parameter table required by "Parameter editing in the settings page and console"; and a read-only source line — `控制台`, `Telegram 聊天`, `收件匣候選` or `收件匣建議 #<id>`, omitted when the source is empty. Fields SHALL be prefilled from the todo; a start stored without a time SHALL show that date at 00:00, and a due date stored with a time SHALL show its date only. When no type exists the select SHALL show `無類型` only with a link to the Settings todo type group. Durations SHALL update every minute while the dialog is open. `儲存` SHALL send `PATCH /api/todos/{id}` with only the changed fields, using null for a cleared value: the status only when changed, `start_at` only when the start field was edited, and `due_at` only when the due date was edited (as a date without time); then close the dialog and refresh the lists. Saving with no changes SHALL close without a request. A blank title SHALL block saving with an error on the field. An API error SHALL keep the dialog open with every input kept and the `error` shown. `取消` and Escape SHALL close the dialog, asking `放棄修改？` first when a field has changed. Focus SHALL move into the dialog when it opens and return to the todo title when it closes.

#### Scenario: Edit title and type

- **GIVEN** an open todo 7 with title `報價單` and no type, and a type `工作` with id 1
- **WHEN** the operator opens it, changes the title to `報價單（新版）`, chooses `工作` and saves
- **THEN** the panel sends `PATCH /api/todos/7` with `title` `報價單（新版）` and `type_id` 1 only

#### Scenario: Clear the due date

- **GIVEN** a todo with due date `2026-11-18`
- **WHEN** the operator clears the due date and saves
- **THEN** the request contains `due_at` null

#### Scenario: Server rejects start after due

- **GIVEN** saving returns HTTP 400 with `error`
- **WHEN** the operator saves
- **THEN** the dialog stays open with the inputs kept and the error shown

#### Scenario: Discard confirmation

- **GIVEN** the operator changed the title in the dialog
- **WHEN** the operator presses Escape
- **THEN** the panel asks `放棄修改？` before closing

#### Scenario: Status control does not open the editor

- **WHEN** the operator selects a todo's status control in a list
- **THEN** the status changes and the editor does not open

#### Scenario: Source line

- **GIVEN** a todo with `source_type` `inbox_advice` and `advice_id` 56
- **WHEN** the editor opens
- **THEN** it shows `收件匣建議 #56`

#### Scenario: Doing todo shows when it started

- **GIVEN** a doing todo that started at `2026-12-02 09:30`, opened at `11:40`
- **WHEN** the editor opens
- **THEN** `進行中` is selected and the status line reads `◐ 12/2 09:30 開始・已進行 2 小時 10 分`

#### Scenario: Done todo shows when it was completed

- **GIVEN** a done todo that started at `12:45` and completed at `14:05` on `2026-12-02`
- **WHEN** the editor opens
- **THEN** the status line reads `✓ 12/2 14:05 完成・從開始到完成 1 小時 20 分`

#### Scenario: Change status in the editor

- **GIVEN** an open todo without a start
- **WHEN** the operator selects `進行中` and saves
- **THEN** the request contains `status` `doing` only, and reopening the editor shows the start the server filled in

#### Scenario: Status line hides while another status is selected

- **GIVEN** the editor is open for a doing todo showing its status line
- **WHEN** the operator selects `完成` before saving
- **THEN** the status line is hidden until the dialog is saved or the stored status is selected again

#### Scenario: Unchanged due date keeps its time

- **GIVEN** a todo whose due is `2026-12-05 18:00`
- **WHEN** the operator changes only the title and saves
- **THEN** the request has no `due_at` and the stored due keeps `18:00`


<!-- @trace
source: todo-editor-two-column
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/photos.go
  - controllers/inbox/controller.go
  - controllers/todosync/controller.go
  - docs/design/frontend.md
  - routers/miniapp.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/planning/todos.js
  - views/js/schedule/automation.js
  - views/js/shared/todo-params.js
  - views/mini/index.html
  - views/mini/mini.css
  - views/mini/todos.js
tests:
  - controllers/inbox/controller_test.go
  - controllers/todosync/controller_test.go
  - routers/miniapp_test.go
-->

---
### Requirement: Calendar type filter

The Calendar tool SHALL show, below the month toolbar and on the same row as the status legend with the legend kept at the right, one toggle button per todo type from `GET /api/todo-types` in their order, followed by `無類型` when at least one loaded todo in the shown month or the undated list has no type. Each toggle SHALL use `aria-pressed`, true when the type is shown. Selecting a shown toggle SHALL turn it gray and hide that type's todos from the month grid, the selected-day list and the undated list; selecting it again SHALL show them. Hidden todos SHALL NOT count toward a date's "further items" count. Schedule items SHALL NOT be affected, and the Overview tool SHALL NOT be affected. The hidden type ids, with `none` for `無類型`, SHALL be stored in the browser's local storage and restored on load; a type not in the stored set SHALL be shown, and ids of deleted types SHALL be ignored. When every toggle is off, the grid area SHALL show `已隱藏所有類型` with a `全部顯示` control that turns every toggle on. When no type exists and no todo lacks a type, no toggle SHALL be shown. Toggle labels SHALL be inserted as text and SHALL meet the hover contrast check.

#### Scenario: Hide a type

- **GIVEN** types `工作` and `生活` and todos of both types on 11/20
- **WHEN** the operator selects `工作`
- **THEN** the `工作` toggle is gray with `aria-pressed` false and 11/20 shows only the `生活` todo in the grid and in the selected-day list

#### Scenario: Schedules stay visible

- **GIVEN** every type toggle is off
- **WHEN** the Calendar tool shows a date with a schedule
- **THEN** the schedule item is still shown

#### Scenario: Remembered after reload

- **GIVEN** the operator turned `生活` off
- **WHEN** the page is reloaded
- **THEN** `生活` is still off and its todos are hidden

#### Scenario: Untyped toggle appears only when needed

- **GIVEN** every loaded todo has a type
- **WHEN** the Calendar tool opens
- **THEN** no `無類型` toggle is shown

#### Scenario: Everything hidden

- **WHEN** the operator turns every toggle off
- **THEN** the grid area shows `已隱藏所有類型`
- **AND** selecting `全部顯示` turns every toggle on

<!-- @trace
source: calendar-type-filter
updated: 2026-11-17
code:
  - src/settings/handlers.rs
  - src/static/css/pages.css
  - tests/setup_detect_logs.rs
  - scripts/test-control-panel.cjs
  - src/settings/tests.rs
  - src/static/index.html
  - src/main.rs
  - src/static/js/planning/calendar.js
  - src/todo_sync/http.rs
-->

---
### Requirement: Todo context menu

Todo rows on the Calendar tool (month grid, selected-day list and undated list) and on the Overview tool SHALL open a context menu with `role="menu"` on a right click, on the context menu key or Shift+F10 while the row or its title has focus, and on a touch long press of 500 milliseconds. The menu SHALL contain, in order, `編輯`, the statuses `未開始`, `進行中` and `完成` as `menuitemradio` items with the current status checked, `設定類型` opening a submenu that lists `無類型` and the types from `GET /api/todo-types` in order with the current type checked, and `取消待辦`. `編輯` SHALL open the todo editor dialog. A status item SHALL send `PATCH /api/todos/{id}` with that status. A type item SHALL send `PATCH /api/todos/{id}` with that `type_id`, or null for `無類型`. `取消待辦` SHALL cancel the todo and show the existing undo notice. A failed request SHALL keep the previous state and show the error as the existing status controls do. The menu SHALL be positioned within the viewport, SHALL support arrow-key navigation, Enter and Escape, SHALL close on Escape, on an outside click or after an action, and SHALL return focus to the row title when closed. Opening the menu SHALL NOT change the todo. Menu labels and type names SHALL be inserted as text, and menu items SHALL meet the hover contrast check. Schedule items SHALL NOT open this menu.

#### Scenario: Change status from the menu

- **GIVEN** an open todo 7 on the Calendar tool
- **WHEN** the operator right-clicks it and selects `進行中`
- **THEN** the panel sends `PATCH /api/todos/7` with status `doing` and the row shows the doing status

#### Scenario: Set a type from the submenu

- **GIVEN** a todo with no type and a type `工作` with id 1
- **WHEN** the operator opens the menu, opens `設定類型` and selects `工作`
- **THEN** the panel sends `PATCH /api/todos/{id}` with `type_id` 1

#### Scenario: Keyboard opening and Escape

- **GIVEN** focus is on a todo title
- **WHEN** the operator presses Shift+F10 and then Escape
- **THEN** the menu opens with its first item focused, closes, and focus returns to the todo title

#### Scenario: Cancel with undo

- **WHEN** the operator selects `取消待辦` from the menu
- **THEN** the todo is cancelled and the undo notice is shown

#### Scenario: Menu stays in the viewport

- **WHEN** the operator right-clicks a todo near the bottom-right corner at 1440×900
- **THEN** the whole menu is inside the viewport

#### Scenario: Schedules have no todo menu

- **WHEN** the operator right-clicks a schedule item
- **THEN** the todo context menu does not open

<!-- @trace
source: todo-context-menu
updated: 2026-11-18
code:
  - src/static/js/settings/todo-types.js
  - scripts/test-control-panel.cjs
  - src/db/userdata.rs
  - src/static/js/planning/todos.js
  - src/static/js/settings/inbox.js
  - src/settings/tests.rs
  - src/mcp/tools.rs
  - src/schedules.rs
  - src/todo_sync/engine.rs
  - src/static/index.html
  - src/settings/handlers.rs
  - src/static/js/planning/calendar.js
  - src/static/css/pages.css
-->

---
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


<!-- @trace
source: overview-completed-todos
updated: 2026-11-18
code:
  - src/inbox/advice_store.rs
  - src/inbox/advice_agent.rs
  - src/settings/handlers.rs
  - src/static/index.html
  - src/static/js/planning/calendar.js
  - src/db/userdata.rs
  - src/brain.rs
  - src/static/css/pages.css
  - scripts/test-control-panel.cjs
  - src/static/js/planning/overview.js
  - src/inbox/advice.rs
  - src/settings/tests.rs
  - src/static/js/planning/todos.js
-->

---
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


<!-- @trace
source: todo-reopen-keeps-doing
updated: 2026-12-02
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/js/planning/overview.js
  - views/js/planning/todos.js
-->

---
### Requirement: Todo list re-render keeps keyboard focus

When the todo list re-renders while an element inside a todo row has focus, and that todo and element still exist after the re-render, focus SHALL return to the same element of the same todo. When the todo no longer exists, focus SHALL move to the list container rather than to the page body.

#### Scenario: Type change response re-renders the list

- **GIVEN** the operator changed a todo's type and moved focus to that todo's title before the update response arrived
- **WHEN** the response re-renders the list
- **THEN** the title of that todo still has focus and Shift+F10 opens its context menu

#### Scenario: Focused todo disappears

- **GIVEN** a todo row element has focus
- **WHEN** a re-render removes that todo
- **THEN** focus moves to the todo list container

<!-- @trace
source: todos-rerender-keeps-focus
updated: 2026-11-28
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/index.html
  - views/js/planning/calendar.js
  - views/js/planning/overview.js
  - views/js/planning/todos.js
-->

---
### Requirement: Todo detail API

The console SHALL serve `GET /api/todos/{id}` in running mode, returning `{"ok": true, "todo": <todo>}` where `<todo>` has the same fields as each item of `GET /api/todos`, including `start_date`, `start_time`, `params`, `source` and `completed_at`, for a todo in any status. An unknown id SHALL return 404 with `找不到待辦`, a non-integer id SHALL return 400, and outside running mode it SHALL answer like the other todo endpoints.

#### Scenario: Done todo with a start

- **GIVEN** a done todo with a start date and time
- **WHEN** a client calls `GET /api/todos/{id}` for it
- **THEN** the response includes its start date and time, its status `done` and its completion time

#### Scenario: Unknown todo

- **WHEN** a client calls `GET /api/todos/987654`
- **THEN** the response is 404 with `找不到待辦`


<!-- @trace
source: todo-detail-api
updated: 2026-12-02
code:
  - CHANGELOG.md
  - cmd/server/wire_gen.go
  - controllers/todo/controller.go
  - controllers/todo/dto/dto.go
  - docs/design/frontend.md
  - routers/console.go
  - scripts/test-views.cjs
  - views/js/planning/todos.js
tests:
  - contract-tests/todos_api_test.go
  - controllers/todo/controller_test.go
  - routers/console_test.go
-->

---
### Requirement: Todo editor loads the current todo

Opening the todo editor from any page or control SHALL load the todo through `GET /api/todos/{id}` and fill every field from that response; it SHALL NOT fill the editor from list or calendar data. If loading fails, the editor SHALL NOT open and the page SHALL show the error. Saving SHALL compare against the loaded todo.

#### Scenario: Edit a done todo from the context menu

- **GIVEN** a done todo with a start date and time shown on the Overview
- **WHEN** the operator chooses Edit from its context menu
- **THEN** the editor shows its start date and time

#### Scenario: Saving an unrelated field keeps the start

- **GIVEN** the editor is open for a todo with a start
- **WHEN** the operator changes only the title and saves
- **THEN** the request contains only the title and the start is unchanged

<!-- @trace
source: todo-detail-api
updated: 2026-12-02
code:
  - CHANGELOG.md
  - cmd/server/wire_gen.go
  - controllers/todo/controller.go
  - controllers/todo/dto/dto.go
  - docs/design/frontend.md
  - routers/console.go
  - scripts/test-views.cjs
  - views/js/planning/todos.js
tests:
  - contract-tests/todos_api_test.go
  - controllers/todo/controller_test.go
  - routers/console_test.go
-->

---
### Requirement: Console keeps one copy of each todo

The console SHALL keep a single client-side record per todo id, filled from `GET /api/todos`, `GET /api/todos/completed`, the todo items of `GET /api/calendar` and `GET /api/todos/{id}`. Every view that shows a todo (Overview lists and week strip, calendar month and day details, context menu, editor) SHALL read its fields from that record. After a successful create, update or status change, the console SHALL reload that todo through `GET /api/todos/{id}` and every view SHALL show the reloaded fields without a page reload.

#### Scenario: Start appears when a todo becomes doing

- **GIVEN** an open todo without a start shown on the Overview
- **WHEN** the operator sets it to doing from the context menu
- **THEN** the Overview shows the start time the server filled in, without reloading the page

#### Scenario: Reopened todo moves to the active list at once

- **GIVEN** a done todo shown in the Overview completed area
- **WHEN** the operator sets it to open from the context menu
- **THEN** it appears in the active list in the same render that removes it from the completed area

#### Scenario: Same todo matches across views

- **GIVEN** a todo shown on both the Overview and the calendar
- **WHEN** the operator changes its title in the editor
- **THEN** both views show the new title without reloading the page

<!-- @trace
source: todo-client-store
updated: 2026-12-02
code:
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/index.html
  - views/js/planning/calendar.js
  - views/js/planning/overview.js
  - views/js/planning/todo-store.js
  - views/js/planning/todos.js
-->

---
### Requirement: Todo updates write only the fields they change

An update through `PATCH /api/todos/{id}` or the todo status MCP tools SHALL write only the fields the request changes plus the fields derived from them (start filled when a todo becomes doing without a start, completion time, `updated_at`), and SHALL leave every other column as stored at write time. Reading the current todo, validating the result and writing SHALL happen in one transaction that holds the write lock from its start. Values SHALL reach SQL only as bound parameters, and column names SHALL come only from fixed names in the code, never from request content.

#### Scenario: Concurrent title edit and status change

- **GIVEN** a todo with title `A` and status `open`
- **WHEN** one request sets the title to `B` and another sets the status to `done`, both started from the same stored todo
- **THEN** the stored todo has title `B` and status `done`

#### Scenario: Request text cannot change the SQL

- **WHEN** a request sets the title to `x', status = 'done' --` or sends an unknown field such as `"status = 'done'"`
- **THEN** the title is stored exactly as sent or the field is ignored, and no other column changes

#### Scenario: Completed list route is not taken by the detail route

- **WHEN** a client calls `GET /api/todos/completed`
- **THEN** it receives the completed list, not a detail lookup for id `completed`

<!-- @trace
source: todo-patch-partial
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/todo/command/update_todo.go
  - application/todo/unit_test/fake/fake.go
  - database/repository/todo.go
  - domain/todo/repository.go
  - domain/todo/when.go
tests:
  - application/todo/unit_test/command/update_todo_test.go
  - controllers/todo/controller_test.go
  - database/repository/todo_integrity_test.go
  - database/repository/todo_range_test.go
  - database/repository/todo_sync_test.go
  - database/repository/todo_test.go
  - database/repository/todo_update_test.go
  - routers/todo_routes_test.go
-->

---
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

<!-- @trace
source: calendar-todo-span
updated: 2026-12-17
code:
  - application/calendar/query/calendar.go
  - controllers/calendar/controller.go
  - domain/todo/span.go
  - domain/todo/when.go
  - views/css/pages.css
  - views/index.html
  - views/js/planning/calendar.js
  - views/js/shared/date.js
  - views/js/shared/todo-store.js
  - views/mini/calendar.js
  - views/mini/mini.css
tests:
  - application/calendar/unit_test/query/calendar_test.go
  - application/todo/unit_test/command/update_todo_test.go
  - contract-tests/console_api_batch11_test.go
  - controllers/calendar/controller_test.go
  - domain/todo/span_test.go
  - domain/todo/when_test.go
  - scripts/test-mini.cjs
  - scripts/test-views.cjs
-->