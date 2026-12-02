# todo-sync Specification

## Purpose

Periodic one-way push of local todos to external services through configured connectors.

## Requirements

### Requirement: Sync links

The system SHALL keep one link per todo and connector with the `external_id`, the hash of the last successfully pushed rendered arguments, the last push time, `active`, and the last error. A todo SHALL have at most one active link.

#### Scenario: One active link per todo

- **GIVEN** todo 7 has an active link to connector A
- **WHEN** a link to connector B is created for todo 7
- **THEN** the link to connector A is no longer active


<!-- @trace
source: todo-sync-engine
updated: 2026-11-18
code:
  - src/todo_sync/engine.rs
  - scripts/test-control-panel.cjs
  - src/todo_sync/fake.rs
  - src/static/css/pages.css
  - src/todo_sync/mod.rs
  - src/main.rs
  - src/db/store.rs
  - src/todo_sync/http.rs
  - src/settings/tests.rs
  - src/static/js/settings/todo-sync.js
  - src/settings/handlers.rs
  - src/static/index.html
  - src/db/schema.sql
  - src/db/todo_sync.rs
-->

---
### Requirement: Sync run

A sync run SHALL process each enabled connector. The target connector of a todo SHALL be the connector of its type, or the default connector when it has no type; a todo without a target SHALL NOT be pushed. For a todo with no active link to its target, the run SHALL call `create_tool` only when the todo status is `open` or `doing` and its status does not map to null, and on success SHALL store the extracted external id as a new active link, deactivating any other link of that todo. For a todo with an active link to its target and an `update_tool`, the run SHALL render `update_args` and SHALL call `update_tool` only when the hash differs from the stored hash. A todo whose active link points to a connector that is no longer its target SHALL have that link deactivated and SHALL be treated as having no link. Deactivated links and their external items SHALL NOT be changed further. A failed call SHALL record the error on the link (or on a pending record for creates) and SHALL be retried in the next run; one todo's failure SHALL NOT stop the others. Runs SHALL NOT block or fail local todo operations.

#### Scenario: New todo is created externally

- **GIVEN** type `工作` maps to connector A and an open todo of type `工作` without a link
- **WHEN** a sync run completes
- **THEN** connector A's create tool was called once and the todo has an active link with the extracted external id

#### Scenario: Unchanged todo is not pushed again

- **GIVEN** a linked todo whose rendered update arguments match the stored hash
- **WHEN** a sync run completes
- **THEN** no tool is called for that todo

#### Scenario: Completed todo is updated

- **GIVEN** a linked todo is marked `done` and `status_map.done` is `已完成`
- **WHEN** a sync run completes
- **THEN** the update tool is called with status `已完成`

#### Scenario: Type moved to another connector

- **GIVEN** a todo linked to connector A whose type now maps to connector B
- **WHEN** a sync run completes
- **THEN** connector B's create tool is called, the new link is active, and the link to A is inactive with no call to A

#### Scenario: Done todo without a link is not created

- **GIVEN** a done todo of a mapped type without a link
- **WHEN** a sync run completes
- **THEN** no create call is made for it

#### Scenario: Failure is retried

- **GIVEN** the create call for a todo fails
- **WHEN** the next sync run completes and the call succeeds
- **THEN** the todo has an active link


<!-- @trace
source: todo-sync-engine
updated: 2026-11-18
code:
  - src/todo_sync/engine.rs
  - scripts/test-control-panel.cjs
  - src/todo_sync/fake.rs
  - src/static/css/pages.css
  - src/todo_sync/mod.rs
  - src/main.rs
  - src/db/store.rs
  - src/todo_sync/http.rs
  - src/settings/tests.rs
  - src/static/js/settings/todo-sync.js
  - src/settings/handlers.rs
  - src/static/index.html
  - src/db/schema.sql
  - src/db/todo_sync.rs
-->

---
### Requirement: Sync schedule and manual run

The system SHALL start a sync run every `interval_hours` hours measured from the end of the previous run, reading the interval at each wait, and SHALL start the first run 5 minutes after startup. `POST /api/todo-sync/run` SHALL start a run immediately and return HTTP 202, or HTTP 409 when a run is in progress, under the same same-origin check. Only one run SHALL execute at a time. Shutdown SHALL stop waiting and SHALL let an in-progress external call finish or time out before exiting.

#### Scenario: Manual run while running

- **GIVEN** a sync run is in progress
- **WHEN** the panel posts `/api/todo-sync/run`
- **THEN** the response is HTTP 409


<!-- @trace
source: todo-sync-engine
updated: 2026-11-18
code:
  - src/todo_sync/engine.rs
  - scripts/test-control-panel.cjs
  - src/todo_sync/fake.rs
  - src/static/css/pages.css
  - src/todo_sync/mod.rs
  - src/main.rs
  - src/db/store.rs
  - src/todo_sync/http.rs
  - src/settings/tests.rs
  - src/static/js/settings/todo-sync.js
  - src/settings/handlers.rs
  - src/static/index.html
  - src/db/schema.sql
  - src/db/todo_sync.rs
-->

---
### Requirement: Sync status

`GET /api/todo-sync/status` SHALL return whether a run is in progress and, per connector, the last run start and end times, the number of successful creates and updates, the number of failures in the last run, the last error, the number of todos with a pending failure, `missing_todos` and `missing_params`. `missing_todos` SHALL be the number of todos that are open or doing and whose push to that connector is held because a required parameter is blank; `missing_params` SHALL list, per parameter label, how many of those todos lack it as `{ "label": <label>, "todos": <count> }`, and a todo that lacks two parameters SHALL be counted under both. Both SHALL be read from the links held by the last runs, so a todo whose parameter was filled stays counted until the next run pushes it.

#### Scenario: Status after a partial failure

- **GIVEN** the last run created 2 items and failed 1
- **WHEN** the panel requests `GET /api/todo-sync/status`
- **THEN** that connector shows 2 successes, 1 failure and the last error

#### Scenario: Status counts todos held for a missing parameter

- **GIVEN** a connector with the required parameter `專案` and two open todos with that parameter blank, held by the last run
- **WHEN** the panel requests `GET /api/todo-sync/status`
- **THEN** that connector shows `missing_todos` 2 and `missing_params` `[{ "label": "專案", "todos": 2 }]`

#### Scenario: Finished todos are not counted

- **GIVEN** a todo held for a missing parameter that has since been completed
- **WHEN** the panel requests `GET /api/todo-sync/status`
- **THEN** that connector's `missing_todos` does not count it

<!-- @trace
source: automation-tab
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/followup/query/followup.go
  - application/followup/unit_test/fake/fake.go
  - application/todosync/dto/status.go
  - application/todosync/query/connector.go
  - application/todosync/unit_test/fake/fake.go
  - controllers/followup/controller.go
  - controllers/todosync/controller.go
  - database/repository/followup.go
  - database/repository/todo_sync.go
  - docs/design/frontend.md
  - domain/followup/followup.go
  - domain/todosync/sync.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/todosync/engine.go
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/schedule/automation.js
  - views/js/schedule/list.js
  - views/js/settings/actions.js
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/nav.js
  - views/js/shell/page-state.js
  - views/js/shell/url.js
tests:
  - application/todosync/unit_test/query/connector_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/todo_sync_test.go
  - controllers/followup/controller_test.go
  - controllers/todosync/controller_test.go
  - database/repository/followup_test.go
  - database/repository/todo_sync_test.go
  - services/todosync/engine_test.go
-->