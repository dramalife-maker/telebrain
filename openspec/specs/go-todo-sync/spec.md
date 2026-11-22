# go-todo-sync Specification

## Purpose

Requires the Go reimplementation's todo connectors, connector parameters and sync engine to behave like the Rust implementation, as verified by the seventh contract test batch, with the data-safety rules from the DBA review.

## Requirements

### Requirement: Connector and parameter parity

The Go implementation SHALL store and validate connectors, connector parameters and routing settings, SHALL clear a connector's token when its URL changes, SHALL keep the stored token when an update omits it, SHALL provide the connector HTTP API and the brain's parameter MCP tools with the same paths, arguments, JSON shapes, status codes and texts as the Rust implementation, and SHALL NOT return token values from the API.

#### Scenario: Connector contract test

- **WHEN** `Test_TodoConnectors_APIAndParams` runs against the Go executable
- **THEN** it passes

---
### Requirement: Sync engine parity

The Go implementation SHALL push todos to their routed connector through the external MCP server as the Rust implementation does: create when no active link exists, extract and store the external id, update when the rendered arguments' hash changes, hold the push and report the missing parameter when a required parameter is absent, run on the configured interval and on manual trigger, and report sync status.

#### Scenario: Sync contract test

- **WHEN** `Test_TodoSync_RunPushAndHold` runs against the Go executable
- **THEN** it passes

---
### Requirement: Sync writes are safe under concurrency

External MCP calls SHALL NOT run inside a database transaction. Writing a push result SHALL run in one short transaction that first deactivates other active links of the todo and then upserts the link; writing an update result SHALL be conditional on the link's current external id. Only one sync run SHALL execute at a time in the process, and a manual trigger during a run SHALL be rejected. A foreign key failure while writing a link SHALL be logged and SHALL NOT abort the rest of the run. Errors stored in `last_error` SHALL have secrets removed.

#### Scenario: Concurrent trigger is rejected

- **GIVEN** a sync run in progress
- **WHEN** a manual sync is triggered
- **THEN** the trigger is rejected and only one run pushes each todo

#### Scenario: Todo deleted during a push

- **GIVEN** a todo that is deleted while its create call is in flight
- **WHEN** the push result is written
- **THEN** the foreign key failure is logged and the run continues with the next todo
