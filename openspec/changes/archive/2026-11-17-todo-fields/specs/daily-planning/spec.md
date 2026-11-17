## MODIFIED Requirements

### Requirement: Todo list API

The system SHALL expose `GET /api/todos` on the loopback listener under the same same-origin check as the settings API. The response SHALL contain `today` and `timezone` derived from `scheduler.timezone`, the todos with status `open` or `doing` limited to 500 rows with `truncated` true when more exist, and `external_destination`. Each todo SHALL contain `id`, `title` (null when empty), `content`, `status`, the raw `due_at`, parsed `due_date` and `due_time`, the raw `start_at`, parsed `start_date` and `start_time`, `type` as `{ id, name }` or null, `completed_at`, `source_type` and `source`. A `due_at` or `start_at` that matches neither `YYYY-MM-DD` nor `YYYY-MM-DD HH:MM` SHALL produce null parsed date and time for that field. `external_destination` SHALL be the configured destination name when the inbox todo destination is external, and null otherwise. When the store is unavailable the response SHALL be HTTP 503 with `ok` false.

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

#### Scenario: Doing todos stay in the list

- **GIVEN** a todo with status `doing`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** the todo is included with `status` of `doing`

#### Scenario: New fields are returned

- **GIVEN** an open todo with title `報價單`, type `工作`, and `start_at` `2026-11-20`
- **WHEN** the panel requests `GET /api/todos`
- **THEN** the todo has `title` `報價單`, `type.name` `工作`, `start_date` `2026-11-20` and null `start_time`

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