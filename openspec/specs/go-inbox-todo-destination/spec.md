# go-inbox-todo-destination Specification

## Purpose

Requires the Go reimplementation's inbox todo destination to behave like the Rust implementation, as verified by the ninth contract test batch, with the idempotency and secret-handling rules from `docs/design/go-inbox-db.md`.

## Requirements

### Requirement: mytodo sink is idempotent

The mytodo sink SHALL return the existing todo id when a todo from the same inbox source already exists, so a retried add creates no second todo.

#### Scenario: Retried add returns the same todo

- **GIVEN** a candidate whose add created a todo and then crashed before the candidate was marked captured
- **WHEN** the add is retried after the claim lease expires
- **THEN** the mytodo sink returns the existing todo id and no second todo is created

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