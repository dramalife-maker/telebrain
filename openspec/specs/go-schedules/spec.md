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

Every gate that allows telebrain MCP tools by permission title (agent schedules, followups, short-lived agents and advice discussion turns) SHALL recognize the title form `telebrain: <tool>` in addition to the forms it already recognizes. Agent schedule and followup sessions SHALL allow a title naming another MCP server in the same form, as part of the unattended permission rule in `schedule-management` "Agent schedule triggers execute via the catalog agent", and an agent schedule session SHALL refuse telebrain tools reserved for followup runs such as `telebrain: followup_complete`. Other gates SHALL keep their current handling of a title naming another MCP server.

#### Scenario: Schedule sends its message with the new title form

- **GIVEN** an agent schedule whose agent requests permission with the title `telebrain: send_message`
- **WHEN** the schedule runs
- **THEN** the request is allowed and the schedule message is delivered

#### Scenario: Other server is allowed in a schedule

- **WHEN** an agent schedule requests permission with the title `other: send_message` and `other` is an MCP server attached to that session
- **THEN** the request is allowed

#### Scenario: Followup-only tool is refused in a schedule

- **WHEN** an agent schedule requests permission with the title `telebrain: followup_complete`
- **THEN** the request is refused

<!-- @trace
source: 03-schedule-agent-projects
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/followup/command/followup.go
  - application/followup/query/followup.go
  - application/followup/unit_test/fake/fake.go
  - application/project/query/project.go
  - application/schedule/command/schedule.go
  - application/schedule/query/schedule.go
  - application/schedule/settings.go
  - application/schedule/unit_test/fake/fake.go
  - application/scheduledraft/scheduledraft.go
  - cmd/rdbms/migrate/files/1796316000_drop_schedule_project.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/app.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/schedule.go
  - controllers/followup/controller.go
  - controllers/schedule/controller.go
  - controllers/schedule/dto/dto.go
  - controllers/scheduledraft/controller.go
  - controllers/selfupdate/controller.go
  - controllers/status/controller.go
  - database/models/followup.go
  - database/models/schedule.go
  - database/repository/followup.go
  - database/repository/schedule.go
  - database/repository/update_preferences.go
  - docs/design/frontend.md
  - domain/agent/agent.go
  - domain/followup/followup.go
  - domain/permission/permission.go
  - domain/schedule/schedule.go
  - domain/scheduledraft/scheduledraft.go
  - domain/settings/registry.go
  - domain/settings/update.go
  - main.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/acp/ask.go
  - services/agent/acp/backend.go
  - services/brain/brain.go
  - services/brain/config_files.go
  - services/brain/gate.go
  - services/conversation/service.go
  - services/desktop/selfupdate/busy.go
  - services/desktop/selfupdate/cleanup.go
  - services/desktop/selfupdate/endpoint.go
  - services/desktop/selfupdate/endpoint_updatetest.go
  - services/desktop/selfupdate/manager.go
  - services/desktop/selfupdate/previous.go
  - services/desktop/selfupdate/schedule.go
  - services/desktop/selfupdate/source.go
  - services/desktop/shell_windows.go
  - services/events/sources.go
  - services/mcp/followup_tools.go
  - services/mcp/schedule_tools.go
  - services/mcp/server.go
  - services/scheduler/activity.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/gate.go
  - services/scheduler/scheduler.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/updates.js
  - views/js/shell/status.js
  - views/js/shell/url.js
tests:
  - application/followup/unit_test/command/command_test.go
  - application/project/unit_test/query/query_test.go
  - application/schedule/unit_test/command/command_test.go
  - application/schedule/unit_test/command/target_guard_test.go
  - application/scheduledraft/unit_test/draft_test.go
  - contract-tests/batch11_helpers_test.go
  - contract-tests/console_api_batch11_test.go
  - controllers/followup/controller_test.go
  - controllers/schedule/controller_test.go
  - controllers/scheduledraft/controller_test.go
  - controllers/selfupdate/controller_test.go
  - database/repository/followup_test.go
  - database/repository/schedule_test.go
  - database/repository/update_preferences_test.go
  - domain/permission/permission_test.go
  - domain/schedule/schedule_test.go
  - domain/scheduledraft/scheduledraft_test.go
  - domain/settings/registry_test.go
  - services/agent/acp/ask_internal_test.go
  - services/brain/home_gate_test.go
  - services/brain/working_test.go
  - services/desktop/selfupdate/busy_test.go
  - services/desktop/selfupdate/cleanup_test.go
  - services/desktop/selfupdate/export_test.go
  - services/desktop/selfupdate/fixture_test.go
  - services/desktop/selfupdate/manager_test.go
  - services/desktop/selfupdate/previous_test.go
  - services/desktop/selfupdate/schedule_test.go
  - services/events/sources_test.go
  - services/mcp/followup_tools_test.go
  - services/mcp/no_project_test.go
  - services/mcp/schedule_tools_test.go
  - services/mcp/short_lived_test.go
  - services/scheduler/activity_test.go
  - services/scheduler/config_files_test.go
  - services/scheduler/followup_test.go
  - services/scheduler/scheduler_test.go
  - services/scheduler/unattended_test.go
-->