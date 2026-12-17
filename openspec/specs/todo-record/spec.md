# todo-record Specification

## Purpose

Meaning and lifecycle of the personal todo fields: title and body, type, planned start, completion time, and source.

## Requirements

### Requirement: Todo title and body

Each todo SHALL have a `title` and a `content` body. A todo created after this change SHALL have a trimmed non-empty `title` of at most 200 Unicode characters, and `content` MAY be empty. Existing todos SHALL keep `title` empty and their `content` unchanged. Wherever a todo is shown or listed, its display title SHALL be `title` when non-empty and otherwise `content`.

#### Scenario: Legacy todo shows its content as title

- **GIVEN** a todo created before this change with `content` `買牛奶` and no `title`
- **WHEN** the todo is listed
- **THEN** its display title is `買牛奶`

#### Scenario: Title is required for new todos

- **WHEN** a todo is created with a blank title
- **THEN** creation is rejected and no todo is stored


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
### Requirement: Todo type reference

A todo MAY reference one todo type by `type_id`. Deleting a todo type SHALL clear `type_id` on every todo referencing it and SHALL NOT delete those todos.

#### Scenario: Deleting a type clears it from todos

- **GIVEN** two todos with type `工作`
- **WHEN** type `工作` is deleted
- **THEN** both todos still exist with no type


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
### Requirement: Todo planned start

A todo MAY have `start_at` in the same formats as `due_at` (`YYYY-MM-DD` or `YYYY-MM-DD HH:MM` of a real date). When a request explicitly sets `start_at` and `due_at` is also set, `start_at` SHALL NOT be later than `due_at`; when either has no time, the comparison SHALL use dates only. When a todo's status changes to `doing` from another status through any path and its resulting `start_at` is empty or later than the current instant (a start without a time counts as 00:00 of its date), the system SHALL set `start_at` to the current local time formatted `YYYY-MM-DD HH:MM` in `scheduler.timezone`, replacing the planned start; this automatic value SHALL NOT be rejected for being later than `due_at`. A todo whose `start_at` is not later than the current instant SHALL keep it when it changes to `doing`, and changing a todo away from `doing` SHALL keep its `start_at`. `start_at` SHALL NOT change whether or where a todo is listed in todo lists; the calendar places todos by their start as its own requirements say.

#### Scenario: Start after due is rejected

- **WHEN** a todo is saved with `start_at` `2026-11-20` and `due_at` `2026-11-18`
- **THEN** the save is rejected

#### Scenario: Same day with times

- **WHEN** a todo is saved with `start_at` `2026-11-20 14:00` and `due_at` `2026-11-20`
- **THEN** the save is accepted

#### Scenario: Starting fills an empty start

- **GIVEN** `scheduler.timezone` is `Asia/Taipei`, the current instant is `2026-11-18T02:30:00Z`, and an open todo without `start_at`
- **WHEN** it changes to `doing`
- **THEN** its `start_at` is `2026-11-18 10:30`

#### Scenario: Existing start is kept

- **GIVEN** an open todo with `start_at` `2026-11-10`
- **WHEN** it changes to `doing` on `2026-11-18`
- **THEN** its `start_at` is still `2026-11-10`

#### Scenario: Starting early replaces a later planned start

- **GIVEN** `scheduler.timezone` is `Asia/Taipei`, the current instant is `2026-12-16T01:00:00Z`, and open todos A with `start_at` `2026-12-18` and B with `start_at` `2026-12-16 14:00`
- **WHEN** both change to `doing`
- **THEN** the `start_at` of both is `2026-12-16 09:00`

#### Scenario: Start of today without time is kept

- **GIVEN** the current local time is `2026-12-16 09:00` and an open todo with `start_at` `2026-12-16`
- **WHEN** it changes to `doing`
- **THEN** its `start_at` is still `2026-12-16`

#### Scenario: Overdue todo is still filled

- **GIVEN** an open todo with `due_at` `2026-11-01` and no `start_at`, on `2026-11-18`
- **WHEN** it changes to `doing`
- **THEN** the status change succeeds and `start_at` is set to the current local time

#### Scenario: Reopening keeps the start

- **GIVEN** a doing todo with `start_at` `2026-11-18 10:30`
- **WHEN** it changes to `open`
- **THEN** its `start_at` is still `2026-11-18 10:30`

#### Scenario: Doing todo keeps a later start until it starts again

- **GIVEN** a todo already `doing` with `start_at` `2026-12-20`, stored before this rule
- **WHEN** its title is edited
- **THEN** its `start_at` is still `2026-12-20`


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
### Requirement: Todo completion time

When a todo changes to status `done` the system SHALL set `completed_at` to the current time; when a `done` todo changes to any other status it SHALL clear `completed_at`. Setting `done` on a todo that is already `done` SHALL keep its `completed_at`. Existing `done` todos without `completed_at` SHALL get `completed_at` from `updated_at` once during migration.

#### Scenario: Reopening clears completion

- **GIVEN** a `done` todo with `completed_at` set
- **WHEN** it changes to `open`
- **THEN** `completed_at` is empty

#### Scenario: Backfill

- **GIVEN** a `done` todo updated at `2026-11-10 12:00:00` without `completed_at`
- **WHEN** the database is migrated
- **THEN** its `completed_at` is `2026-11-10 12:00:00`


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
### Requirement: Todo source

A todo SHALL record `source_type` and a JSON `source`. Todos created from the console SHALL use `manual` with `{}`. Todos added from an Inbox candidate through the built-in destination SHALL use `inbox_candidate` with the captured message `chat_id`, `thread_id` (null without a topic) and `message_id`. Todos added by the brain with a chat id SHALL use `chat` with `chat_id` and `thread_id`; with an advice id they SHALL use `inbox_advice` with `advice_id`. When the brain supplies neither, `source_type` and `source` SHALL be empty. Existing todos SHALL keep both empty. `source` SHALL only hold identifiers, never message text.

#### Scenario: Inbox candidate source

- **WHEN** an Inbox candidate from chat -100 topic 42 message 500 is added to the built-in todo destination
- **THEN** the new todo has `source_type` `inbox_candidate` and `source` with `chat_id` -100, `thread_id` `42` and `message_id` 500

#### Scenario: Console source

- **WHEN** a todo is created from the console
- **THEN** its `source_type` is `manual`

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