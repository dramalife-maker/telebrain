# schedule-management Specification

## Purpose

TBD - created by archiving change 'redesign-schedules-table'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/schedules.rs`（`next_after` 時間計算，cron 用
`croner`、時區用 `chrono-tz` 取代 Python 的 `croniter`/`zoneinfo`）、`src/scheduler.rs`
（`tick`/`fire`/`advance`/`run_agent`）、`src/mcp/tools.rs`（`schedule_add`/`schedule_list`/
`schedule_get`/`schedule_edit`/`schedule_remove` 工具）、`src/db/userdata.rs`（排程 CRUD）、
`src/db/store.rs`（`due_schedules`／`set_next_run`／`cancel_schedule`）。

## Requirements

### Requirement: Schedule record fields and validation

A schedule SHALL be stored with the fields `id, title, kind, prompt, cron, is_recurring, next_run, status, chat_id, message_thread_id, sphere, project_id, agent_type, agent_model, created_at`. `kind` SHALL be either `static` or `agent`. `sphere` SHALL be either `personal` or `work`. When `kind` is `static`, `agent_type`, `agent_model`, and `project_id` SHALL be `NULL`. When `kind` is `agent`, `agent_type` SHALL be non-`NULL` and SHALL match an entry key in the currently loaded agent catalog (`config.agents`).

#### Scenario: Creating a static schedule with an agent-only field set

- **WHEN** a caller creates a schedule with `kind=static` and a non-null `agent_type`
- **THEN** the system SHALL reject the creation with a validation error

#### Scenario: Creating an agent schedule with an unknown agent_type

- **WHEN** a caller creates a schedule with `kind=agent` and an `agent_type` that does not exist in the loaded agent catalog
- **THEN** the system SHALL reject the creation with a validation error

#### Scenario: Creating an agent schedule with a valid catalog key

- **WHEN** a caller creates a schedule with `kind=agent` and an `agent_type` matching a catalog entry
- **THEN** the system SHALL accept the creation


<!-- @trace
source: redesign-schedules-table
updated: 2026-08-04
code:
  - src/telebrain/db/store.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/schedules.py
  - src/telebrain/config.py
  - src/telebrain/executor.py
  - src/telebrain/__main__.py
  - src/telebrain/scheduler.py
  - README.md
  - config.example.yaml
  - src/telebrain/db/userdata.py
  - src/telebrain/mcp/server.py
  - docs/architecture.html
  - src/telebrain/db/schema.sql
tests:
  - tests/test_executor.py
  - tests/test_scheduler.py
  - tests/test_mcp_tools.py
  - tests/test_schedules.py
  - tests/test_schema_schedules.py
-->

---
### Requirement: Recurring schedule next-run computation

When `is_recurring` is true, `cron` SHALL hold a cron expression interpreted in the global schedule timezone. The system SHALL compute `next_run` as the next cron-matching time strictly after a given reference time, expressed in UTC.

#### Scenario: Computing the next occurrence of a recurring schedule

- **WHEN** the system computes the next run for a recurring schedule with a cron expression and a reference time
- **THEN** the system SHALL return the next matching time after the reference time, converted to UTC

##### Example: daily 09:00 cron in the default timezone

- **GIVEN** cron expression `0 9 * * *`, global timezone `Asia/Taipei`, reference time `2026-08-04T01:00:00Z` (09:00 Taipei)
- **WHEN** the system computes the next run
- **THEN** the result SHALL be `2026-08-05T01:00:00Z` (09:00 Taipei the following day)


<!-- @trace
source: redesign-schedules-table
updated: 2026-08-04
code:
  - src/telebrain/db/store.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/schedules.py
  - src/telebrain/config.py
  - src/telebrain/executor.py
  - src/telebrain/__main__.py
  - src/telebrain/scheduler.py
  - README.md
  - config.example.yaml
  - src/telebrain/db/userdata.py
  - src/telebrain/mcp/server.py
  - docs/architecture.html
  - src/telebrain/db/schema.sql
tests:
  - tests/test_executor.py
  - tests/test_scheduler.py
  - tests/test_mcp_tools.py
  - tests/test_schedules.py
  - tests/test_schema_schedules.py
-->

---
### Requirement: One-time schedule next-run computation and expiry

When `is_recurring` is false, `cron` SHALL hold an ISO-8601 local datetime string interpreted in the global schedule timezone when no explicit offset is present. The system SHALL treat a one-time schedule whose target time is at or before the reference time as expired.

#### Scenario: One-time schedule target time is in the future

- **WHEN** the system computes the next run for a non-recurring schedule whose `cron` value is a local datetime after the reference time
- **THEN** the system SHALL return that time converted to UTC

#### Scenario: One-time schedule target time has already passed

- **WHEN** the system computes the next run for a non-recurring schedule whose `cron` value is a local datetime at or before the reference time
- **THEN** the system SHALL return no next run time, signaling the schedule is expired


<!-- @trace
source: redesign-schedules-table
updated: 2026-08-04
code:
  - src/telebrain/db/store.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/schedules.py
  - src/telebrain/config.py
  - src/telebrain/executor.py
  - src/telebrain/__main__.py
  - src/telebrain/scheduler.py
  - README.md
  - config.example.yaml
  - src/telebrain/db/userdata.py
  - src/telebrain/mcp/server.py
  - docs/architecture.html
  - src/telebrain/db/schema.sql
tests:
  - tests/test_executor.py
  - tests/test_scheduler.py
  - tests/test_mcp_tools.py
  - tests/test_schedules.py
  - tests/test_schema_schedules.py
-->

---
### Requirement: Static schedule triggers send prompt content verbatim

When a schedule with `kind=static` triggers, the system SHALL send the `prompt` field content, unmodified, to the schedule's `chat_id` and `message_thread_id`. The system SHALL NOT invoke any agent for a `static` schedule.

#### Scenario: A static schedule fires

- **WHEN** a `static` schedule's `next_run` time is reached
- **THEN** the system SHALL send the schedule's `prompt` text to its `chat_id`/`message_thread_id` without passing it to an agent


<!-- @trace
source: redesign-schedules-table
updated: 2026-08-04
code:
  - src/telebrain/db/store.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/schedules.py
  - src/telebrain/config.py
  - src/telebrain/executor.py
  - src/telebrain/__main__.py
  - src/telebrain/scheduler.py
  - README.md
  - config.example.yaml
  - src/telebrain/db/userdata.py
  - src/telebrain/mcp/server.py
  - docs/architecture.html
  - src/telebrain/db/schema.sql
tests:
  - tests/test_executor.py
  - tests/test_scheduler.py
  - tests/test_mcp_tools.py
  - tests/test_schedules.py
  - tests/test_schema_schedules.py
-->

---
### Requirement: Agent schedule triggers execute via the catalog agent

When a schedule with `kind=agent` triggers, the system SHALL look up the agent catalog entry keyed by `agent_type`, SHALL use that entry's `command`/`args`/`profile`, and SHALL override the entry's `model` with `agent_model` when `agent_model` is non-`NULL`. The system SHALL apply the existing bypass-permission execution arguments, since no interactive user is available to answer a permission prompt at trigger time. When opening the agent ACP session for that trigger, the system SHALL pass the telebrain built-in MCP server in `mcp_servers` (hybrid attach). The resulting output SHALL be sent to the schedule's `chat_id`/`message_thread_id`.

#### Scenario: An agent schedule fires with an explicit model override

- **WHEN** an `agent` schedule with a non-null `agent_model` triggers
- **THEN** the system SHALL execute the catalog agent identified by `agent_type` using `agent_model` in place of the catalog entry's configured model, with bypass-permission arguments applied, and SHALL send the execution result to the schedule's `chat_id`/`message_thread_id`

#### Scenario: An agent schedule fires with no model override

- **WHEN** an `agent` schedule with a null `agent_model` triggers
- **THEN** the system SHALL execute the catalog agent identified by `agent_type` using that catalog entry's configured default model

#### Scenario: Agent schedule session receives telebrain MCP

- **WHEN** an `agent` schedule triggers
- **THEN** the ACP session open for that trigger includes the telebrain built-in MCP server in `mcp_servers`


<!-- @trace
source: schedule-hybrid-user-mcp
updated: 2026-08-06
code:
  - uv.lock
  - src/telebrain/__main__.py
  - src/telebrain/scheduler.py
  - scripts/spike_mcp_add_vs_replace.py
tests:
  - tests/test_scheduler.py
-->

---
### Requirement: Schedule triggers do not persist run records or resumable sessions

Schedule triggers SHALL NOT create a record in the `runs` table and SHALL NOT persist a resumable agent session identifier. Each `agent`-kind trigger SHALL start a new, independent agent conversation with no continuation from a prior trigger of the same schedule.

#### Scenario: Two consecutive triggers of the same recurring agent schedule

- **WHEN** a recurring `agent` schedule triggers twice in succession
- **THEN** the second trigger SHALL start a new agent conversation with no reference to the session from the first trigger, and neither trigger SHALL create a `runs` row


<!-- @trace
source: redesign-schedules-table
updated: 2026-08-04
code:
  - src/telebrain/db/store.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/schedules.py
  - src/telebrain/config.py
  - src/telebrain/executor.py
  - src/telebrain/__main__.py
  - src/telebrain/scheduler.py
  - README.md
  - config.example.yaml
  - src/telebrain/db/userdata.py
  - src/telebrain/mcp/server.py
  - docs/architecture.html
  - src/telebrain/db/schema.sql
tests:
  - tests/test_executor.py
  - tests/test_scheduler.py
  - tests/test_mcp_tools.py
  - tests/test_schedules.py
  - tests/test_schema_schedules.py
-->

---
### Requirement: Schedule trigger failures are reported via chat, not silently persisted

When execution of a triggered schedule (static send or agent execution) raises an error, the system SHALL send a failure notification identifying the schedule to the schedule's `chat_id`/`message_thread_id`. The system SHALL NOT allow a trigger failure to be recorded only in application logs or the database without also notifying the chat.

#### Scenario: An agent schedule's execution raises an error

- **WHEN** an `agent` schedule's catalog agent execution raises an exception during a trigger
- **THEN** the system SHALL send a failure notification naming the schedule to its `chat_id`/`message_thread_id`


<!-- @trace
source: redesign-schedules-table
updated: 2026-08-04
code:
  - src/telebrain/db/store.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/schedules.py
  - src/telebrain/config.py
  - src/telebrain/executor.py
  - src/telebrain/__main__.py
  - src/telebrain/scheduler.py
  - README.md
  - config.example.yaml
  - src/telebrain/db/userdata.py
  - src/telebrain/mcp/server.py
  - docs/architecture.html
  - src/telebrain/db/schema.sql
tests:
  - tests/test_executor.py
  - tests/test_scheduler.py
  - tests/test_mcp_tools.py
  - tests/test_schedules.py
  - tests/test_schema_schedules.py
-->

---
### Requirement: Schedule lifecycle status transitions

A schedule's `status` SHALL be either `active` or `done`. There SHALL NOT be a paused state. A recurring schedule SHALL transition to `done` only when a caller explicitly cancels it; it SHALL NOT transition to `done` automatically due to execution failures. A non-recurring schedule SHALL transition to `done` automatically immediately after its single trigger fires, regardless of whether that trigger succeeded or failed.

#### Scenario: A recurring schedule fails repeatedly

- **WHEN** a recurring `active` schedule's trigger fails on consecutive occurrences
- **THEN** the schedule's `status` SHALL remain `active`

#### Scenario: A one-time schedule fires

- **WHEN** a non-recurring `active` schedule's single trigger fires
- **THEN** the system SHALL set the schedule's `status` to `done` after the trigger completes, whether the trigger succeeded or failed

#### Scenario: A caller cancels a recurring schedule

- **WHEN** a caller explicitly cancels an `active` recurring schedule
- **THEN** the system SHALL set the schedule's `status` to `done`

<!-- @trace
source: redesign-schedules-table
updated: 2026-08-04
code:
  - src/telebrain/db/store.py
  - src/telebrain/mcp/tools.py
  - src/telebrain/schedules.py
  - src/telebrain/config.py
  - src/telebrain/executor.py
  - src/telebrain/__main__.py
  - src/telebrain/scheduler.py
  - README.md
  - config.example.yaml
  - src/telebrain/db/userdata.py
  - src/telebrain/mcp/server.py
  - docs/architecture.html
  - src/telebrain/db/schema.sql
tests:
  - tests/test_executor.py
  - tests/test_scheduler.py
  - tests/test_mcp_tools.py
  - tests/test_schedules.py
  - tests/test_schema_schedules.py
-->

---
### Requirement: Schedule summaries include the prompt content

Any text returned by `schedule_add`, `schedule_edit`, or `schedule_list` that summarizes a schedule SHALL include that schedule's `prompt` content. The summary for a single schedule (as returned by `schedule_add` or `schedule_edit`) SHALL include the `prompt` in full, without truncation. The summary for each schedule within a `schedule_list` listing SHALL include the `prompt` truncated to at most 60 characters, with an ellipsis appended when the `prompt` exceeds that length, and shown in full (no ellipsis) when the `prompt` is 60 characters or fewer.

#### Scenario: Creating a schedule echoes the full prompt

- **WHEN** `schedule_add` successfully creates a schedule
- **THEN** the returned confirmation text contains the exact `prompt` that was passed in, in full

#### Scenario: Editing a schedule echoes the full current prompt

- **WHEN** `schedule_edit` successfully updates a schedule (regardless of which fields were changed)
- **THEN** the returned confirmation text contains the schedule's current full `prompt`

#### Scenario: Listing schedules truncates a long prompt

- **WHEN** `schedule_list` is called and a schedule's `prompt` is longer than 60 characters
- **THEN** that schedule's line in the listing shows the first 60 characters of the `prompt` followed by an ellipsis

#### Scenario: Listing schedules shows a short prompt in full

- **WHEN** `schedule_list` is called and a schedule's `prompt` is 60 characters or fewer
- **THEN** that schedule's line in the listing shows the full `prompt` with no ellipsis

##### Example: truncation boundary

| prompt length | Listing shows |
| --- | --- |
| 40 chars | all 40 characters, no ellipsis |
| 60 chars | all 60 characters, no ellipsis |
| 61 chars | first 60 characters, then an ellipsis |
| 200 chars | first 60 characters, then an ellipsis |

<!-- @trace
source: schedule-summary-shows-prompt
updated: 2026-08-06
code:
  - uv.lock
  - src/telebrain/mcp/tools.py
  - src/telebrain/chat/telegram.py
  - src/telebrain/brain.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_logging.py
  - tests/test_telegram.py
-->

---
### Requirement: Caller can fetch one schedule by id

The system SHALL expose an MCP tool `schedule_get` that accepts a `schedule_id` and returns a human-readable summary of that schedule. The summary SHALL include the schedule's `prompt` in full, without truncation, using the same single-schedule summary format as successful `schedule_add` / `schedule_edit` confirmations. When no schedule exists for the given id, the tool SHALL return an error string and SHALL NOT invent or return another schedule's data. Done and otherwise inactive schedules that still exist in storage SHALL be returned normally (with their status visible in the summary).

#### Scenario: Getting an existing schedule returns full details including prompt

- **WHEN** `schedule_get` is called with the id of an existing schedule
- **THEN** the returned text contains that schedule's id, title, kind, and the exact full `prompt` stored for it (no truncation ellipsis for a prompt longer than 60 characters)

##### Example: long prompt is not truncated

- **GIVEN** a schedule whose `prompt` is 80 characters long
- **WHEN** `schedule_get` is called with that schedule's id
- **THEN** the returned text contains all 80 characters of the `prompt` and does not append an ellipsis after the first 60 characters

#### Scenario: Missing schedule id returns an error

- **WHEN** `schedule_get` is called with an id that does not exist
- **THEN** the returned text indicates an error and mentions that schedule id

<!-- @trace
source: add-schedule-get
updated: 2026-08-06
code:
  - src/telebrain/mcp/tools.py
  - uv.lock
tests:
  - tests/test_mcp_tools.py
-->