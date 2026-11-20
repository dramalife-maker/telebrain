# go-todos-mcp-events Specification

## Purpose

Requires the Go reimplementation's todo API, MCP todo tools and server-sent events to behave like the Rust implementation, as verified by the contract tests.

## Requirements

### Requirement: Todo and todo type API parity

The Go implementation SHALL serve `/api/todos`, `/api/todos/{id}`, `/api/todos/completed`, `/api/todo-types` and `/api/todo-types/{id}` with the same methods, request fields, response fields, status codes and validation as the Rust implementation, including automatic start time when a todo becomes `doing`, completion time, source fields and parameter merge rules. Writes SHALL go through `application` commands and reads through `application` queries.

#### Scenario: Console todo contract tests

- **WHEN** the contract tests `Test_ConsoleTodos_CreateListUpdate_Roundtrip`, `Test_ConsoleTodos_RejectInvalidWrites_Table` and `Test_ConsoleTodos_Complete_MovesToCompletedList` run against the Go executable
- **THEN** they pass


<!-- @trace
source: go-todos-mcp-events
updated: 2026-11-20
code:
  - application/todo
  - application/todotype
  - cmd/server/wire.go
  - controllers/events
  - controllers/mcp
  - controllers/todo
  - controllers/todotype
  - database/repository/todo.go
  - database/repository/todo_type.go
  - domain/event
  - domain/todo
  - routers/console.go
  - services/events
  - services/mcp
-->

---
### Requirement: MCP todo tools parity

The Go implementation SHALL expose a Streamable HTTP MCP endpoint on the same listener and path as the Rust implementation, with the same token check, providing `mytodo_add`, `mytodo_list`, `mytodo_update`, `mytodo_start`, `mytodo_complete`, `mytodo_cancel` and `mytodo_type_list` with the same arguments, the same error texts and, on success, the same confirmation card format as the Rust implementation. Tools SHALL call `application` commands and queries rather than accessing the database directly.

#### Scenario: MCP todo contract tests

- **WHEN** the contract tests `Test_MCPTodoTools_ReturnConfirmationCard_Sequence`, `Test_MCPTodoTools_ReportError_MissingTodo` and `Test_MCPTodoTools_Add_AppearsInConsole` run against the Go executable
- **THEN** they pass


<!-- @trace
source: go-todos-mcp-events
updated: 2026-11-20
code:
  - application/todo
  - application/todotype
  - cmd/server/wire.go
  - controllers/events
  - controllers/mcp
  - controllers/todo
  - controllers/todotype
  - database/repository/todo.go
  - database/repository/todo_type.go
  - domain/event
  - domain/todo
  - routers/console.go
  - services/events
  - services/mcp
-->

---
### Requirement: Server-sent events parity

The Go implementation SHALL serve `GET /api/events` with the same event stream behavior as the Rust implementation: a `hello` event on connect, a comment line at least every 25 seconds, at most 16 open streams with HTTP 503 beyond, a `resync` event when a subscriber falls behind, and repeated changes to one topic within 200 milliseconds sent as one event. Topics SHALL be published by `application` commands after their transaction commits; every committed write to todos or todo types SHALL publish `todos`.

#### Scenario: Event contract tests

- **WHEN** the contract tests `Test_Events_Stream_StartsWithHello` and `Test_Events_Todos_EmittedAfterMCPAdd` run against the Go executable
- **THEN** they pass

#### Scenario: Burst is merged

- **WHEN** five todos are updated through application commands within 200 milliseconds
- **THEN** a subscriber receives exactly one `todos` event for that burst

<!-- @trace
source: go-todos-mcp-events
updated: 2026-11-20
code:
  - application/todo
  - application/todotype
  - cmd/server/wire.go
  - controllers/events
  - controllers/mcp
  - controllers/todo
  - controllers/todotype
  - database/repository/todo.go
  - database/repository/todo_type.go
  - domain/event
  - domain/todo
  - routers/console.go
  - services/events
  - services/mcp
-->