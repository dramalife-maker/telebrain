# inbox-todo-destination Specification

## Purpose

Lets the operator choose where confirmed inbox items are written as personal todos: the built-in mytodo store or an external todo tool reached through an operator-configured HTTP MCP server. Defines the sink contract, failure semantics, and destination settings.

## Requirements

### Requirement: Sinks return an opaque ref and failures leave the record unprocessed

A todo sink SHALL return an opaque string `ref` on success and a failure reason on error. The system SHALL mark an inbox record `captured` only after its sink returned a `ref`. When the sink fails, the record status SHALL remain unchanged and the confirmation keyboard row SHALL keep its add and dismiss buttons.

#### Scenario: Sink failure keeps record unprocessed

- **WHEN** the operator presses add and the sink returns a failure
- **THEN** the record status is not `captured`
- **THEN** the callback query is answered with an alert containing the failure reason
- **THEN** the keyboard row keeps its add and dismiss buttons

#### Scenario: Sink success marks captured

- **WHEN** the operator presses add and the sink returns ref `R1`
- **THEN** the record is marked `captured`
- **THEN** the callback query is answered with a toast containing `R1`

#### Scenario: In-flight press is not run twice

- **WHEN** the operator presses add for a record whose sink call is still running
- **THEN** no second sink call starts for that record
- **THEN** the callback query is answered with a toast reporting that the item is being processed


<!-- @trace
source: inbox-todo-destination
updated: 2026-10-06
code:
  - src/chat/telegram.rs
  - src/db/settings.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/confirm.rs
  - src/settings/tests.rs
  - src/inbox/mod.rs
  - src/inbox/sink.rs
  - README.md
-->

---
### Requirement: Todo content carries a record id marker

The content passed to every sink SHALL contain a line `id: <chat_id>:<thread_key>:<message_id>` immediately after the `msg:` line, where `thread_key` is the `thread_id` string or `_` when `thread_id` is null.

#### Scenario: Marker line for a forum topic

- **WHEN** content is built for chat `-100123`, thread `42`, message `9001`
- **THEN** the content contains the line `id: -100123:42:9001`

#### Scenario: Marker line for a null thread

- **WHEN** content is built for chat `111`, null thread, message `5`
- **THEN** the content contains the line `id: 111:_:5`


<!-- @trace
source: inbox-todo-destination
updated: 2026-10-06
code:
  - src/chat/telegram.rs
  - src/db/settings.rs
  - src/settings/page.html
  - src/db/schema.sql
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/confirm.rs
  - src/settings/tests.rs
  - src/inbox/mod.rs
  - src/inbox/sink.rs
  - README.md
-->

---
### Requirement: Confirmed inbox items are always written to mytodo

Every add-to-todos action for an inbox item SHALL write the todo through the built-in mytodo sink. The settings SHALL NOT contain a todo destination, an MCP server name, an MCP URL, a destination token or a destination instruction; a settings save or import containing `inbox.todo_destination`, `inbox.todo_mcp_name`, `inbox.todo_mcp_url`, `inbox.todo_mcp_token` or `inbox.todo_instruction` SHALL be rejected as an unknown field. The `app_settings` table SHALL NOT have the corresponding columns; opening a database that has them SHALL drop them through a versioned migration and keep every other setting unchanged. The settings page SHALL NOT show a todo destination section.

#### Scenario: Add writes a local todo

- **WHEN** the operator adds an inbox item to todos from Telegram or the console
- **THEN** a mytodo todo is created with the record id marker and the item stores its ref

#### Scenario: Old destination key is rejected

- **WHEN** a settings save contains `inbox.todo_destination`
- **THEN** the save is rejected with the unknown-field error and stored settings are unchanged

#### Scenario: Existing database loses the destination columns

- **GIVEN** a database whose `app_settings` has the destination columns and other non-default settings
- **WHEN** the application opens it
- **THEN** the destination columns no longer exist and every other setting has its previous value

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