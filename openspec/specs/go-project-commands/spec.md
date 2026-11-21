# go-project-commands Specification

## Purpose

Requires the Go reimplementation's `/project` management subcommands to behave like the Rust implementation, as verified by the sixth contract test batch.

## Requirements

### Requirement: Project management command parity

The Go implementation SHALL handle `/project list`, `/project add`, `/project writable` and `/project remove` for the configured admin with the same parsing, replies and database effects as the Rust implementation. `/project remove` SHALL have the same effects as `DELETE /api/projects/{id}`, and every write SHALL go through the project application commands and publish the project event topic after commit.

#### Scenario: Project command contract test

- **WHEN** `Test_ProjectSlash_ListAddWritableRemove` runs against the Go executable
- **THEN** it passes

<!-- @trace
source: go-project-commands
updated: 2026-11-22
code:
  - contract-tests/README.md
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/fakemcp.go
tests:
  - contract-tests/batch7_helpers_test.go
  - contract-tests/document_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/todo_connectors_test.go
  - contract-tests/todo_sync_test.go
-->