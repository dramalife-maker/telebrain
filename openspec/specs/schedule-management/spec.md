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

A schedule SHALL be stored with the fields `id, title, kind, prompt, cron, is_recurring, next_run, status, chat_id, message_thread_id, sphere, project_id, agent_type, agent_model, template_id, created_at`. `kind` SHALL be either `static` or `agent`. `sphere` SHALL be either `personal` or `work`. When `kind` is `static`, `agent_type`, `agent_model`, and `project_id` SHALL be `NULL`. When `kind` is `agent`, `agent_type` SHALL be non-`NULL` and SHALL match an entry key in the currently loaded agent catalog (`config.agents`). `template_id` SHALL be `NULL` unless the schedule was created by applying a schedule template, in which case it SHALL hold that template's `id`. `template_id` SHALL NOT be constrained by a foreign key, since the template catalog is compile-time data rather than a database table.

#### Scenario: Creating a static schedule with an agent-only field set

- **WHEN** a caller creates a schedule with `kind=static` and a non-null `agent_type`
- **THEN** the system SHALL reject the creation with a validation error

#### Scenario: Creating an agent schedule with an unknown agent_type

- **WHEN** a caller creates a schedule with `kind=agent` and an `agent_type` that does not exist in the loaded agent catalog
- **THEN** the system SHALL reject the creation with a validation error

#### Scenario: Creating an agent schedule with a valid catalog key

- **WHEN** a caller creates a schedule with `kind=agent` and an `agent_type` matching a catalog entry
- **THEN** the system SHALL accept the creation

#### Scenario: Schedule created without a template has a null template_id

- **WHEN** a caller creates a schedule through the existing manual creation path (not via applying a template)
- **THEN** the created schedule's `template_id` SHALL be `NULL`


<!-- @trace
source: schedule-templates
updated: 2026-09-21
code:
  - src/settings/page.html
  - src/lib.rs
  - src/schedule_templates.rs
  - init_headers.txt
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/mcp/tools.rs
  - .tmp_mcp_init.json
  - src/scheduler.rs
  - src/db/schema.sql
  - src/db/userdata.rs
  - init_body.txt
  - src/settings/tests.rs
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

When a schedule with `kind=agent` triggers, the system SHALL look up the agent catalog entry keyed by `agent_type`, SHALL launch it with its provider's kind, effective command, effective args and environment variables, and SHALL override the entry's `model` with `agent_model` when `agent_model` is non-`NULL`. The system SHALL apply the existing schedule permission handling, since no interactive user is available to answer a permission prompt at trigger time. When opening the agent ACP session for that trigger, the system SHALL pass the telebrain built-in MCP server in `mcp_servers` (hybrid attach). The resulting output SHALL be sent to the schedule's `chat_id`/`message_thread_id`.

#### Scenario: An agent schedule fires with an explicit model override

- **WHEN** an `agent` schedule with a non-null `agent_model` triggers
- **THEN** the system SHALL execute the catalog agent identified by `agent_type` through its provider using `agent_model` in place of the catalog entry's configured model, and SHALL send the execution result to the schedule's `chat_id`/`message_thread_id`

#### Scenario: An agent schedule fires with no model override

- **WHEN** an `agent` schedule with a null `agent_model` triggers
- **THEN** the system SHALL execute the catalog agent identified by `agent_type` using that catalog entry's configured default model

#### Scenario: Agent schedule session receives telebrain MCP

- **WHEN** an `agent` schedule triggers
- **THEN** the ACP session open for that trigger includes the telebrain built-in MCP server in `mcp_servers`


<!-- @trace
source: ai-provider-entity
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/query/list_brain_profiles.go
  - cmd/rdbms/migrate/files/1795181516_update_agents_table.go
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/providers.go
  - controllers/setup/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - pkg/rdbms/open.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/registry.go
  - services/agent/resolver.go
  - services/events/tables.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/detail.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - cmd/rdbms/migrate/sessions_schema_test.go
  - contract-tests/ai_provider_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/resume_rederive_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/settings/providers_test.go
  - controllers/setup/controller_test.go
  - database/repository/session_test.go
  - database/repository/settings_agents_test.go
  - database/repository/settings_providers_test.go
  - database/repository/settings_test.go
  - database/repository/todo_integrity_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - pkg/rdbms/open_log_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/events/tables_test.go
  - services/supervisor/supervisor_test.go
-->

---
### Requirement: Schedule triggers do not persist run records or resumable sessions

Schedule triggers SHALL NOT create a record in the `runs` table and SHALL NOT persist a resumable agent session identifier. The only run data persisted SHALL be the latest outcome on the schedule row, as defined in "Schedule run outcome is recorded". Each `agent`-kind trigger SHALL start a new, independent agent conversation with no continuation from a prior trigger of the same schedule.

#### Scenario: Two consecutive triggers of the same recurring agent schedule

- **WHEN** a recurring `agent` schedule triggers twice in succession
- **THEN** the second trigger SHALL start a new agent conversation with no reference to the session from the first trigger, and neither trigger SHALL create a `runs` row

---
### Requirement: Schedule trigger failures are reported via chat, not silently persisted

When execution of a triggered schedule (static send or agent execution) raises an error, the system SHALL send a failure notification identifying the schedule to the schedule's `chat_id`/`message_thread_id`. The system SHALL NOT allow a trigger failure to be recorded only in application logs or the database without also notifying the chat. Recording the failure on the schedule row SHALL NOT replace or delay the chat notification. A bounded-timeout abandonment of an agent execution (initialization handshake or prompt execution exceeding its configured limit) SHALL be treated as an execution error for the purposes of this requirement, and SHALL be reported through the same chat notification path as any other execution failure.

#### Scenario: An agent schedule's execution raises an error

- **WHEN** an `agent` schedule's catalog agent execution raises an exception during a trigger
- **THEN** the system SHALL send a failure notification naming the schedule to its `chat_id`/`message_thread_id`

#### Scenario: An agent schedule's execution times out

- **WHEN** an `agent` schedule's catalog agent execution is abandoned due to exceeding its initialization or prompt-execution timeout
- **THEN** the system SHALL send a failure notification naming the schedule to its `chat_id`/`message_thread_id`, using the same notification path as a non-timeout execution error

---
### Requirement: Schedule lifecycle status transitions

A schedule's `status` SHALL be either `active` or `done`. An `active` schedule SHALL be paused when `paused_at` is set and SHALL NOT trigger while paused. A recurring schedule SHALL transition to `done` only when a caller explicitly cancels it, and SHALL be removed only when a caller deletes it; it SHALL NOT transition to `done` automatically due to execution failures. A non-recurring schedule SHALL transition to `done` automatically immediately after its single trigger fires, regardless of whether that trigger succeeded or failed.

#### Scenario: A recurring schedule fails repeatedly

- **WHEN** a recurring `active` schedule's trigger fails on consecutive occurrences
- **THEN** the schedule's `status` SHALL remain `active`

#### Scenario: A one-time schedule fires

- **WHEN** a non-recurring `active` schedule's single trigger fires
- **THEN** the system SHALL set the schedule's `status` to `done` after the trigger completes, whether the trigger succeeded or failed

#### Scenario: A caller cancels a recurring schedule

- **WHEN** a caller explicitly cancels an `active` recurring schedule
- **THEN** the system SHALL set the schedule's `status` to `done`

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

---
### Requirement: Caller can force-execute an active schedule immediately without advancing lifecycle

The system SHALL expose an MCP tool named `schedule_execute` that accepts a `schedule_id`. When the identified schedule exists and has `status` equal to `active`, the system SHALL immediately perform one execution using the same kind-specific behavior as a normal schedule trigger (`static` sends the prompt content verbatim to the bound chat/thread; `agent` opens a fresh catalog-agent session with schedule permission semantics and does not persist a run record or resume a prior session), and SHALL report success or failure to the bound chat/thread using the same notification paths as schedule triggers. The system SHALL NOT update that schedule's `next_run` or `status` as part of this forced execution (including NOT marking a one-shot schedule done). When the id is unknown or the schedule is not `active`, the tool SHALL return an error string and SHALL NOT execute. When the forced execution is abandoned due to a bounded timeout (initialization handshake or prompt execution), the tool's returned string SHALL explicitly state that the execution timed out, SHALL include the elapsed timeout threshold in seconds, and SHALL state that the underlying process has been terminated and cleaned up.

#### Scenario: Force-execute active static schedule leaves next_run and status unchanged

- **WHEN** an active `static` schedule exists with a future `next_run`
- **AND** the caller invokes `schedule_execute` with that schedule's id
- **THEN** the system sends that schedule's prompt content to the bound chat/thread
- **AND** the schedule's `next_run` and `status` remain unchanged

#### Scenario: Force-execute active agent schedule leaves lifecycle unchanged

- **WHEN** an active `agent` schedule exists
- **AND** the caller invokes `schedule_execute` with that schedule's id
- **THEN** the system runs one fresh agent session for that schedule's prompt
- **AND** the schedule's `next_run` and `status` remain unchanged
- **AND** no durable run/history row is created for that execution

#### Scenario: Unknown schedule id is rejected

- **WHEN** the caller invokes `schedule_execute` with an id that does not exist
- **THEN** the tool returns an error
- **AND** no chat notification is required for that rejection

#### Scenario: Non-active schedule is rejected

- **WHEN** the caller invokes `schedule_execute` for a schedule whose `status` is not `active`
- **THEN** the tool returns an error
- **AND** the system does not send the schedule prompt or start an agent session

#### Scenario: Forced execution times out during initialization or prompt execution

- **WHEN** the caller invokes `schedule_execute` for an active `agent` schedule
- **AND** the resulting agent execution is abandoned due to exceeding its initialization or prompt-execution timeout
- **THEN** the tool's returned string SHALL state that the execution timed out
- **AND** the returned string SHALL include the timeout threshold in seconds that was exceeded
- **AND** the returned string SHALL state that the underlying process has been terminated and cleaned up
- **AND** the schedule's `next_run` and `status` SHALL remain unchanged

##### Example: lifecycle preservation

| before status | before next_run | execute result | after status | after next_run |
| ------------- | --------------- | -------------- | ------------ | -------------- |
| active | future time T | runs once | active | T (unchanged) |
| done | null/any | error | done | unchanged |
| active (missing id) | — | error | — | — |
| active (agent times out) | future time T | timeout error, process cleaned up | active | T (unchanged) |


<!-- @trace
source: acp-timeout-process-cleanup
updated: 2026-09-03
code:
  - src/scheduler.rs
  - Cargo.toml
  - src/agents/acp.rs
  - src/agents/base.rs
  - src/bin/acp_shim.rs
  - tests/acp_init_timeout.rs
  - tests/acp_shim_job.rs
-->

---
### Requirement: schedule_execute is available to the resident brain

The `schedule_execute` tool name SHALL be included in the telebrain MCP tool allowlist used by the resident brain (the same mechanism as other `schedule_*` tools). The tool result SHALL be a short status string and SHALL NOT be required to contain the full static prompt body or the full agent transcript.

#### Scenario: Allowlisted permission titles include schedule_execute

- **WHEN** the brain permission gate evaluates an allowlisted title for `schedule_execute`
- **THEN** the gate allows that ask

#### Scenario: Tool result stays short on success

- **WHEN** `schedule_execute` succeeds for an active schedule
- **THEN** the tool result identifies success and the schedule id
- **AND** the tool result is not required to include the entire delivered prompt or agent output

<!-- @trace
source: schedule-execute-now
updated: 2026-08-09
code:
  - src/mcp/tools.rs
  - src/db/store.rs
  - README.md
  - src/main.rs
  - src/scheduler.rs
  - examples/mcp_smoke.rs
-->

---
### Requirement: Schedule pause and resume

Pausing an `active` schedule SHALL set `paused_at` to the current UTC time and keep `next_run` unchanged. Resuming SHALL clear `paused_at` and set `next_run` to the next occurrence after the current time, without running occurrences missed while paused. Resuming a non-recurring schedule whose time has passed SHALL fail with an error asking to change the time first, leaving it paused. Pausing or resuming a `done` schedule SHALL fail. Pausing an already paused schedule, or resuming one that is not paused, SHALL succeed without change. Editing a paused schedule SHALL NOT resume it. Executing a paused schedule on demand SHALL run it and SHALL NOT change its paused state. The settings API SHALL expose `POST /api/schedules/{id}/pause` and `POST /api/schedules/{id}/resume`, and MCP SHALL expose `schedule_pause` and `schedule_resume` with the same behavior.

#### Scenario: Paused schedule does not trigger

- **GIVEN** a recurring schedule due now is paused
- **WHEN** the scheduler runs
- **THEN** the schedule does not trigger

#### Scenario: Resume skips missed occurrences

- **GIVEN** a schedule firing daily at 07:00 was paused for three days
- **WHEN** it is resumed at 10:00
- **THEN** `next_run` is 07:00 of the next day

#### Scenario: Expired one-time schedule

- **GIVEN** a paused one-time schedule whose time has passed
- **WHEN** the caller resumes it
- **THEN** resuming fails with `這個一次性排程的時間已過，請先修改時間`
- **AND** the schedule stays paused

---
### Requirement: Schedule run outcome is recorded

After each trigger and each on-demand execution, the system SHALL record on the schedule `last_run_at` in UTC, `last_result` and `last_error`. A successful static send or agent execution SHALL record `ok` and clear `last_error`. An agent execution error or timeout SHALL record `failed` with the error summary truncated to 500 characters. A trigger skipped for being too late SHALL record `skipped` and clear `last_error`. A failure to write the record SHALL be logged and SHALL NOT affect the chat notification or later triggers.

#### Scenario: Failure is recorded and notified

- **WHEN** an agent schedule's execution raises an error
- **THEN** `last_result` is `failed` with the error summary
- **AND** the failure notification is still sent to the schedule's chat

#### Scenario: Success clears the previous error

- **GIVEN** a schedule whose `last_result` is `failed`
- **WHEN** its next trigger succeeds
- **THEN** `last_result` is `ok` and `last_error` is null

##### Example: outcomes

| Trigger outcome | `last_result` | `last_error` |
| --------------- | ------------- | ------------ |
| static send | `ok` | null |
| agent success | `ok` | null |
| agent error | `failed` | error summary |
| agent timeout | `failed` | timeout summary |
| too late | `skipped` | null |

---
### Requirement: Schedule deletion and status filters

`DELETE /api/schedules/{id}` SHALL remove the schedule row regardless of status and SHALL return HTTP 404 when it does not exist. MCP `schedule_remove` SHALL keep marking the schedule `done`. `GET /api/schedules` and `GET /api/schedules/{id}` SHALL return `paused_at`, `last_run_at`, `last_result` and `last_error`. The `status` filter SHALL accept `active` for active and not paused, `paused` for active and paused, `failed` for active, not paused and `last_result` of `failed`, `done`, and `all` or omitted for every schedule.

#### Scenario: Delete a schedule

- **WHEN** the panel deletes schedule 5
- **THEN** `GET /api/schedules/5` returns HTTP 404

#### Scenario: Failed filter excludes paused

- **GIVEN** a paused schedule whose `last_result` is `failed`
- **WHEN** the panel requests `GET /api/schedules?status=failed`
- **THEN** the schedule is not included

---
### Requirement: Shared schedule creation validation

MCP `schedule_add` and `POST /api/schedules` SHALL validate a new schedule with the same rules and error texts: required title, prompt, cron and chat id; `kind` of `static` or `agent`; `sphere` of `personal` or `work`; no agent type, model or project for `static`; an enabled catalog agent for `agent`; a known project name; a parseable rule whose first run is in the future. `POST /api/schedules` SHALL additionally require `chat_id` to be an allowed chat, SHALL use the request's `message_thread_id` as given, and SHALL return HTTP 201 with the created schedule in the shape of `GET /api/schedules/{id}`, or HTTP 400 with `error`.

#### Scenario: Create from the panel

- **WHEN** the panel posts a valid static schedule for an allowed chat
- **THEN** the response is HTTP 201 and `GET /api/schedules/<id>` returns it

#### Scenario: Chat outside the allowlist

- **WHEN** the panel posts a schedule whose `chat_id` is not in `chat.allowed`
- **THEN** the response is HTTP 400 and no schedule is created

#### Scenario: Expired one-time schedule

- **WHEN** the panel posts a one-time schedule whose time has passed
- **THEN** the response is HTTP 400 with the same error text `schedule_add` returns

---
### Requirement: Schedule rule preview

`POST /api/schedules/preview` with `cron` and `is_recurring` SHALL return `{ ok: true, next_run }` with the next run in UTC, without calling any agent, or HTTP 400 with `error` when the rule cannot be parsed or a one-time time has passed.

#### Scenario: Weekly rule

- **WHEN** the panel previews `0 9 * * 1` with `is_recurring` true
- **THEN** `next_run` is the next Monday 09:00 in `scheduler.timezone`, expressed in UTC

#### Scenario: Invalid rule

- **WHEN** the panel previews `61 9 * * *`
- **THEN** the response is HTTP 400 with `error`

---
### Requirement: Schedule draft from a sentence

`POST /api/schedules/draft` with a non-empty `sentence` SHALL open a new session of the configured brain agent and model that has no MCP tools and denies every permission request, ask it to return one schedule as JSON, close the session, and SHALL NOT write any schedule or touch the brain's conversation session. The request context given to the agent SHALL include the current local time and `scheduler.timezone`, the allowed chats with their labels, the home chat, the enabled agents and the enabled projects. The draft SHALL use the home chat and home topic when the sentence names no chat, the brain agent when an agent schedule names no agent, `personal` when the sphere is unclear, and a null `agent_model`. The draft SHALL pass the shared creation validation, and the response SHALL include its `next_run`. The response SHALL be HTTP 400 for an empty sentence, 409 while another draft is running, 422 with `error` when the agent declines or its output is not a valid schedule, 502 when the agent run fails, 503 when the drafter is unavailable and 504 after 120 seconds. When the client aborts the request the session SHALL be closed.

#### Scenario: Weekly reminder

- **GIVEN** the drafter returns `{"title":"寫週報","kind":"static","prompt":"記得寫週報","is_recurring":true,"cron":"0 9 * * 1","sphere":"work","chat_id":"<home chat>","agent_type":null,"project":null}`
- **WHEN** the panel posts `每週一早上 9 點提醒我寫週報`
- **THEN** the response is HTTP 200 with that draft and its `next_run`
- **AND** no schedule is created

#### Scenario: Agent declines

- **GIVEN** the drafter returns `{"error":"看不出時間"}`
- **WHEN** the panel posts a sentence
- **THEN** the response is HTTP 422 with `error` containing `看不出時間`

#### Scenario: Draft outside the allowlist

- **GIVEN** the drafter returns a draft whose `chat_id` is not allowed
- **WHEN** the panel posts a sentence
- **THEN** the response is HTTP 422

#### Scenario: Second draft while one is running

- **GIVEN** a draft request is in progress
- **WHEN** the panel posts another sentence
- **THEN** the response is HTTP 409

---
### Requirement: Panel edits the schedule rule and kind

`PUT /api/schedules/{id}` SHALL accept optional `cron` and `is_recurring`, which SHALL be sent together. When they are present the system SHALL validate the rule with the same rules and error texts as MCP `schedule_edit`, SHALL set `next_run` to the next occurrence after the current time, SHALL reject a rule whose first run has passed with HTTP 400, and SHALL keep `paused_at` unchanged. A request with an `agent` field SHALL set `kind` to `agent`; a request without it SHALL set `kind` to `static` and clear `agent_type`, `agent_model` and `project_id`. Editing a done schedule SHALL fail with HTTP 400.

#### Scenario: Change a weekly rule to daily

- **GIVEN** active schedule 1 with `cron` `0 9 * * 1`
- **WHEN** the panel sends `PUT /api/schedules/1` with `cron` `0 7 * * *` and `is_recurring` true
- **THEN** `GET /api/schedules/1` returns `cron` `0 7 * * *` and `next_run` is the next 07:00 in `scheduler.timezone`, expressed in UTC

#### Scenario: Rule without is_recurring

- **WHEN** the panel sends `cron` without `is_recurring`
- **THEN** the response is HTTP 400 and the schedule is unchanged

#### Scenario: Paused schedule keeps paused

- **GIVEN** a paused schedule
- **WHEN** the panel changes its rule
- **THEN** `paused_at` is unchanged

#### Scenario: Agent schedule becomes a reminder

- **GIVEN** an agent schedule with a project
- **WHEN** the panel sends `PUT` without `agent`
- **THEN** `kind` is `static` and `agent_type`, `agent_model` and `project_id` are null