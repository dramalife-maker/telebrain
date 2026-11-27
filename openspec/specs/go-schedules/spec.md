# go-schedules Specification

## Purpose

Requires the Go reimplementation's schedule records, MCP tools, HTTP API and scheduler to behave like the Rust implementation, as verified by the fifth contract test batch.

## Requirements

### Requirement: Schedule data and tool parity

The Go implementation SHALL store schedules with the same fields, validation, next-run computation, expiry and lifecycle transitions as the Rust implementation, and SHALL provide the MCP tools `schedule_add`, `schedule_list`, `schedule_get`, `schedule_edit`, `schedule_remove`, `schedule_pause`, `schedule_resume` and `schedule_execute`, and the HTTP routes `/api/schedules`, `/api/schedules/preview`, `/api/schedules/{id}`, `/api/schedules/{id}/pause` and `/api/schedules/{id}/resume`, with the same arguments, JSON shapes, status codes, summary texts and error texts. Writes SHALL go through application commands and SHALL publish the schedule event topic after commit.

#### Scenario: Schedule data contract tests

- **WHEN** `Test_Schedule_CreateValidation`, `Test_Schedule_NextRunAndPreview`, `Test_Schedule_SummaryGetDeleteFilter` and `Test_Schedule_PauseResumeAndLifecycle` run against the Go executable
- **THEN** they pass

---
### Requirement: Scheduler execution parity

The Go implementation SHALL run a background scheduler that polls every `poll_interval_seconds`, SHALL deliver a static schedule's content verbatim to its target chat, SHALL execute an agent schedule through the catalog agent without persisting a run record or a resumable session, SHALL report a trigger failure through chat and record the run outcome, and SHALL let `schedule_execute` run an active schedule immediately without advancing its lifecycle, as the Rust implementation does. The scheduler SHALL stop with the shared shutdown path.

#### Scenario: Scheduler contract tests

- **WHEN** `Test_Schedule_ExecuteStaticAndAgent` and `Test_Schedule_FailureReportedAndOutcomeRecorded` run against the Go executable
- **THEN** they pass

#### Scenario: Time-driven trigger

- **GIVEN** an active one-time schedule whose next run is in the past, using an injectable clock
- **WHEN** the scheduler ticks
- **THEN** the schedule runs once and its lifecycle advances as in the Rust implementation

#### Scenario: A due schedule is claimed once

- **GIVEN** one due schedule and two scheduler ticks running concurrently
- **WHEN** both ticks find the schedule due
- **THEN** only one tick claims it with a conditional update and the schedule runs exactly once

---
### Requirement: Schedule tables are rebuilt safely

The migration that brings `schedules`, `followups` and `doc_downloads` to the Go schema SHALL rebuild each table inside the migration runner's transaction by renaming the old table, creating the new one and copying the rows, SHALL refuse to rebuild a table that another table references through a foreign key, SHALL keep the AUTOINCREMENT high-water mark, SHALL run `PRAGMA foreign_key_check` before commit and roll back on any violation, and SHALL keep every existing row. The rebuilt tables SHALL use `AUTOINCREMENT` ids, INTEGER chat and thread identifiers, `+08:00` time text constrained by CHECK, and CHECK constraints on enumerated and boolean columns. Rows written by the Rust implementation in UTC without an offset SHALL be converted.

#### Scenario: Rust schedule rows survive the rebuild

- **GIVEN** a schedule row written by the Rust implementation with a TEXT chat id and a UTC `next_run` without offset
- **WHEN** the migration runs
- **THEN** the row is kept with an INTEGER chat id and `next_run` converted to `+08:00`, and `PRAGMA foreign_key_check` reports nothing

---
### Requirement: Permission titles of current claude-agent-acp are recognized

Every gate that allows telebrain MCP tools by permission title (agent schedules, followups, short-lived agents and advice discussion turns) SHALL recognize the title form `telebrain: <tool>` in addition to the forms it already recognizes. A title naming another MCP server in the same form SHALL still be refused as an unknown tool.

#### Scenario: Schedule sends its message with the new title form

- **GIVEN** an agent schedule whose agent requests permission with the title `telebrain: send_message`
- **WHEN** the schedule runs
- **THEN** the request is allowed and the schedule message is delivered

#### Scenario: Other server is still refused

- **WHEN** an agent schedule requests permission with the title `other: send_message`
- **THEN** the request is refused as an unknown tool

<!-- @trace
source: acp-permission-title-server-colon
updated: 2026-11-27
code:
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/schedule.go
  - contract-tests/internal/agentscript/script.go
  - services/mcp/server.go
tests:
  - contract-tests/schedule_exec_test.go
  - services/brain/advice_test.go
  - services/mcp/permission_titles_test.go
  - services/scheduler/run_credentials_test.go
  - services/scheduler/scheduler_test.go
-->