## ADDED Requirements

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
