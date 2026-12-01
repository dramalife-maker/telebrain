## ADDED Requirements

### Requirement: Todo detail API

The console SHALL serve `GET /api/todos/{id}` in running mode, returning `{"ok": true, "todo": <todo>}` where `<todo>` has the same fields as each item of `GET /api/todos`, including `start_date`, `start_time`, `params`, `source` and `completed_at`, for a todo in any status. An unknown id SHALL return 404 with `找不到待辦`, a non-integer id SHALL return 400, and outside running mode it SHALL answer like the other todo endpoints.

#### Scenario: Done todo with a start

- **GIVEN** a done todo with a start date and time
- **WHEN** a client calls `GET /api/todos/{id}` for it
- **THEN** the response includes its start date and time, its status `done` and its completion time

#### Scenario: Unknown todo

- **WHEN** a client calls `GET /api/todos/987654`
- **THEN** the response is 404 with `找不到待辦`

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
