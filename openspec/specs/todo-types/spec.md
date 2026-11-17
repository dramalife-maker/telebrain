# todo-types Specification

## Purpose

Operator-managed list of todo types (for example work and life) that todos reference, stored locally and edited from Settings.

## Requirements

### Requirement: Todo type list storage

The system SHALL store todo types in a `todo_types` table with an integer `id`, a unique trimmed non-empty `name` of at most 20 Unicode characters, and an integer `sort_order`. The list SHALL be returned ordered by `sort_order` then `id`. The table SHALL start empty.

#### Scenario: Names are unique after trimming

- **GIVEN** a type named `工作`
- **WHEN** a type named ` 工作 ` is added
- **THEN** the add is rejected and only one `工作` exists


<!-- @trace
source: todo-types
updated: 2026-11-17
code:
  - src/db/userdata.rs
  - src/static/js/shell/url.js
  - src/static/js/settings/readfirst.js
  - src/settings/tests.rs
  - src/static/js/settings/chat.js
  - src/static/js/settings/todo-types.js
  - src/db/schema.sql
  - scripts/test-control-panel.cjs
  - src/static/index.html
  - src/static/css/pages.css
  - docs/design/frontend.md
  - src/settings/handlers.rs
  - src/static/js/settings/actions.js
-->

---
### Requirement: Todo type API

The system SHALL expose `GET /api/todo-types` returning `types` with `id`, `name`, `sort_order`, `todo_count` (the number of todos referencing the type) and `connector_id` (null when none), `POST /api/todo-types` accepting `name` and appending the type at the end, `PATCH /api/todo-types/{id}` accepting an optional `name`, an optional `sort_order` and an optional `connector_id`, and `DELETE /api/todo-types/{id}`, under the same same-origin check as the settings API. POST SHALL return HTTP 201 with the new `id`. A blank name, a name longer than 20 characters, a duplicate name, or an unknown `connector_id` SHALL return HTTP 400 with `error`. An unknown id SHALL return HTTP 404. DELETE SHALL clear the type from every todo referencing it and SHALL return HTTP 200 with `cleared` equal to the number of todos whose type was cleared. When the store is unavailable every endpoint SHALL return HTTP 503.

#### Scenario: Add and list

- **WHEN** the panel posts `生活` and then `工作`
- **THEN** `GET /api/todo-types` lists `生活` before `工作`

#### Scenario: Rename

- **GIVEN** a type `工作` with id 1
- **WHEN** the panel patches id 1 with name `公事`
- **THEN** `GET /api/todo-types` lists `公事` with id 1

#### Scenario: Duplicate name is rejected

- **GIVEN** a type `工作`
- **WHEN** the panel posts `工作`
- **THEN** the response is HTTP 400 with `error`

#### Scenario: Delete unknown type

- **WHEN** the panel deletes a type id that does not exist
- **THEN** the response is HTTP 404

#### Scenario: Count and clear on delete

- **GIVEN** type `工作` is referenced by 3 todos
- **WHEN** the panel requests `GET /api/todo-types` and then deletes `工作`
- **THEN** `todo_count` of `工作` is 3 and the delete returns `cleared` 3

#### Scenario: Unknown connector

- **WHEN** the panel patches a type with a `connector_id` that does not exist
- **THEN** the response is HTTP 400 and the type is unchanged

<!-- @trace
source: todo-sync-connectors
updated: 2026-11-17
code:
  - src/todo_sync/mod.rs
  - docs/design/frontend.md
  - src/db/todo_sync.rs
  - Cargo.toml
  - src/db/userdata.rs
  - src/static/index.html
  - src/todo_sync/fake.rs
  - src/db/schema.sql
  - src/static/js/settings/readfirst.js
  - src/static/js/settings/todo-sync.js
  - src/static/js/shell/url.js
  - src/db/mod.rs
  - src/settings/tests.rs
  - src/static/js/settings/chat.js
  - src/lib.rs
  - src/settings/handlers.rs
  - src/todo_sync/http.rs
  - src/static/css/pages.css
  - src/todo_sync/template.rs
  - src/static/js/settings/actions.js
  - src/todo_sync/client.rs
  - src/db/store.rs
  - scripts/test-control-panel.cjs
-->