## MODIFIED Requirements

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
