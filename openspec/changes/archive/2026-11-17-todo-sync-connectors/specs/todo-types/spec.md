## MODIFIED Requirements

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