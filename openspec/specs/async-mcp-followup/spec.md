# async-mcp-followup Specification

## Purpose

TBD - created by archiving change 'async-mcp-followup'. Update Purpose after archive.

## Requirements

### Requirement: Followups are stored separately from schedules

The system SHALL persist deferred MCP progress checks in a dedicated `followups` table that is independent of the `schedules` table. Followup rows SHALL NOT appear in `schedule_list` results, SHALL NOT be creatable or editable through `schedule_*` tools, and SHALL NOT appear in the settings UI schedule surfaces. Each active followup row SHALL store at least: a title, a self-contained agent prompt, target `chat_id`, optional `message_thread_id`, catalog `agent_type`, optional `agent_model` and project binding, `next_run`, `interval_seconds`, `attempt_count`, and `status` where status is one of `active`, `done`, or `abandoned`.

#### Scenario: Creating a followup does not create a schedule row

- **WHEN** a caller successfully creates a followup via `followup_add`
- **THEN** a row exists in `followups` with `status=active`
- **AND** `schedule_list` does not include that followup

#### Scenario: Process restart keeps active followups

- **WHEN** an `active` followup exists with a future `next_run`
- **AND** the telebrain process restarts before that time
- **THEN** the followup remains `active` with the same identity and `next_run` after restart


<!-- @trace
source: async-mcp-followup
updated: 2026-09-08
code:
  - src/chat/rich_message.rs
  - src/followup.rs
  - src/placeholder_status.rs
  - src/inbox/runtime.rs
  - src/agents/acp.rs
  - src/bin/acp_shim.rs
  - src/inbox/record.rs
  - src/logging.rs
  - src/inbox/confirm.rs
  - src/permissions.rs
  - src/telegram_user/session_store.rs
  - src/mcp/tools.rs
  - tauri.conf.json
  - src/projects.rs
  - Cargo.toml
  - src/mcp/relay.rs
  - src/inbox/digest.rs
  - src/telegram_user/receive.rs
  - src/inbox/candidates.rs
  - src/inbox/mention.rs
  - src/inbox/summary.rs
  - src/settings/handlers.rs
  - src/telegram_user/grammers_login.rs
  - src/db/schema.sql
  - src/brain.rs
  - src/lib.rs
  - src/inbox/names.rs
  - src/settings/state.rs
  - src/inbox/schedule.rs
  - src/inbox/mod.rs
  - examples/mcp_smoke.rs
  - src/inbox/store.rs
  - src/inbox/gate.rs
  - src/db/userdata.rs
  - src/settings/tests.rs
  - src/agents/profiles/kiro.rs
  - src/inbox/capture.rs
  - src/db/settings.rs
  - src/telegram_user/auth.rs
  - src/telegram_user/mod.rs
  - src/agents/profiles/claude_code.rs
  - src/inbox/classifier.rs
  - src/agents/profiles/cursor.rs
  - src/agents/profiles/codex.rs
  - src/main.rs
  - src/chat/telegram.rs
  - src/inbox/pipeline.rs
  - src/db/store.rs
  - CHANGELOG.md
  - src/scheduler.rs
  - src/mcp/server.rs
-->

---
### Requirement: Brain can create cancel and list followups via MCP

The telebrain MCP server SHALL expose `followup_add`, `followup_list`, and `followup_cancel`. `followup_add` SHALL require non-empty `title`, `prompt`, `chat_id`, and a catalog-valid `agent_type`; it SHALL accept optional `message_thread_id`, `interval_seconds` (default 300, minimum 60), and `agent_model`, and SHALL NOT accept a project. On success it SHALL set `next_run` to approximately now plus `interval_seconds` and `attempt_count` to 0. `followup_list` SHALL return followup rows only. `followup_cancel` SHALL delete an `active` followup so it is no longer due and no longer listed; unknown ids SHALL return an error string without affecting other rows. These tool names SHALL be included in the brain tool allowlist and permission-title generation.

#### Scenario: followup_add schedules the first check about five minutes out

- **WHEN** `followup_add` succeeds with default `interval_seconds`
- **THEN** the new row has `interval_seconds=300`
- **AND** `next_run` is within a small clock skew of now+300 seconds

##### Example: default interval

| Field | Value |
| ----- | ----- |
| interval_seconds omitted | 300 |
| next_run | now + 300s (± few seconds) |

#### Scenario: followup_add rejects unknown agent_type

- **WHEN** `followup_add` is called with an `agent_type` absent from the agent catalog
- **THEN** the tool returns an error string
- **AND** no followup row is inserted

#### Scenario: followup_cancel stops further runs

- **WHEN** an `active` followup id `N` exists
- **AND** a caller invokes `followup_cancel` for `N`
- **THEN** followup `N` is deleted, no longer selected as due by the followup runner and no longer listed


<!-- @trace
source: followup-delete-on-finish
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/followup/command/followup.go
  - application/followup/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1796800000_delete_finished_followups.go
  - cmd/rdbms/migrate/version.go
  - database/repository/followup.go
  - domain/followup/followup.go
  - services/mcp/followup_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
tests:
  - cmd/rdbms/migrate/followups_cleanup_test.go
  - contract-tests/followup_test.go
  - database/repository/followup_test.go
  - services/brain/followup_test.go
  - services/mcp/followup_tools_test.go
  - services/mcp/short_lived_test.go
  - services/scheduler/coworker_test.go
  - services/scheduler/followup_test.go
  - services/scheduler/run_credentials_test.go
-->

---
### Requirement: Due followups run a fresh short-lived agent

When the followup runner selects an `active` row whose `next_run` is due, the system SHALL open a new catalog-agent ACP session for that row's `agent_type` (with an optional model override), with the agent's home as its working directory and the agent's accessible projects given with the same opening prompt as a conversation session of that agent, SHALL apply the unattended permission rule defined in schedule-management "Agent schedule triggers execute via the catalog agent", SHALL attach the telebrain built-in MCP server via hybrid `mcp_servers`, SHALL NOT resume a prior followup or brain session, and SHALL prompt with the stored followup `prompt` (including enough context for the agent to identify the followup id for completion). The runner SHALL NOT hold the resident brain session lock for the target `(chat_id, message_thread_id)` while only waiting for the followup's future `next_run`. Intermediate progress updates to the user SHALL be delivered through the agent's normal reply channel tools (such as `send_message`) to the followup's bound chat/thread, and SHALL NOT be silent-injected into the resident brain session.

#### Scenario: A due followup opens a fresh agent with telebrain MCP attached

- **WHEN** an `active` followup becomes due
- **THEN** the system starts one new agent session for that followup's `agent_type`
- **AND** the session open includes the telebrain built-in server in `mcp_servers`
- **AND** the resident brain session for that chat/thread is not kept busy solely because the followup was waiting to become due

#### Scenario: Intermediate progress does not notify the brain session

- **WHEN** a followup agent sends a progress update to Telegram during an attempt that does not complete the followup
- **THEN** the resident brain session for that conversation does not receive a followup-result silent prompt for that progress text


#### Scenario: Followup runs in the agent home

- **GIVEN** agent `crm-devops` whose home is `E:\work\crm-tools`
- **WHEN** a followup of `crm-devops` becomes due
- **THEN** its session's working directory is `E:\work\crm-tools`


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

---
### Requirement: Incomplete attempts reschedule until limit then abandon

After a due followup agent run finishes, if the followup is still `active` (the completion tool was not successfully applied), the system SHALL increment `attempt_count` and set `next_run` to now plus that row's `interval_seconds`. When `attempt_count` reaches 24 without completion, the system SHALL set `status=abandoned`, SHALL send a failure notification to the bound chat/thread, and SHALL NOT perform a successful followup-result silent brain notify. Agent execution errors or timeouts on an attempt SHALL count toward `attempt_count` the same way as a finished run that did not complete, while the status remains `active` until the limit is reached.

#### Scenario: Unfinished check schedules the next attempt five minutes later

- **WHEN** a due followup with `interval_seconds=300` and `attempt_count=0` runs
- **AND** `followup_complete` is not successfully called
- **THEN** the row remains `active` with `attempt_count=1`
- **AND** `next_run` is approximately now+300 seconds

#### Scenario: Twenty-four unfinished attempts abandon the followup

- **WHEN** a followup reaches `attempt_count=24` still without successful `followup_complete`
- **THEN** its status becomes `abandoned`
- **AND** the bound chat/thread receives a failure notification
- **AND** no successful followup-result silent prompt is delivered to the resident brain


<!-- @trace
source: async-mcp-followup
updated: 2026-09-08
code:
  - src/chat/rich_message.rs
  - src/followup.rs
  - src/placeholder_status.rs
  - src/inbox/runtime.rs
  - src/agents/acp.rs
  - src/bin/acp_shim.rs
  - src/inbox/record.rs
  - src/logging.rs
  - src/inbox/confirm.rs
  - src/permissions.rs
  - src/telegram_user/session_store.rs
  - src/mcp/tools.rs
  - tauri.conf.json
  - src/projects.rs
  - Cargo.toml
  - src/mcp/relay.rs
  - src/inbox/digest.rs
  - src/telegram_user/receive.rs
  - src/inbox/candidates.rs
  - src/inbox/mention.rs
  - src/inbox/summary.rs
  - src/settings/handlers.rs
  - src/telegram_user/grammers_login.rs
  - src/db/schema.sql
  - src/brain.rs
  - src/lib.rs
  - src/inbox/names.rs
  - src/settings/state.rs
  - src/inbox/schedule.rs
  - src/inbox/mod.rs
  - examples/mcp_smoke.rs
  - src/inbox/store.rs
  - src/inbox/gate.rs
  - src/db/userdata.rs
  - src/settings/tests.rs
  - src/agents/profiles/kiro.rs
  - src/inbox/capture.rs
  - src/db/settings.rs
  - src/telegram_user/auth.rs
  - src/telegram_user/mod.rs
  - src/agents/profiles/claude_code.rs
  - src/inbox/classifier.rs
  - src/agents/profiles/cursor.rs
  - src/agents/profiles/codex.rs
  - src/main.rs
  - src/chat/telegram.rs
  - src/inbox/pipeline.rs
  - src/db/store.rs
  - CHANGELOG.md
  - src/scheduler.rs
  - src/mcp/server.rs
-->

---
### Requirement: Completing a followup notifies the resident brain with the final result only

The telebrain MCP server SHALL expose `followup_complete` that accepts a followup id and a non-empty `result_summary`. When invoked for an `active` followup, the system SHALL mark that followup `done`, SHALL ensure the bound chat/thread receives a final user-visible result (using the agent's already-relayed reply if present, otherwise sending `result_summary`), and SHALL deliver exactly one followup-result silent prompt containing `result_summary` to the resident brain session for that exact `(chat_id, message_thread_id)`, including non-main-chat task topics. If that brain session is live and not holding an in-flight `prompt()` lock, the silent prompt SHALL be delivered immediately and the followup then deleted. If the session is busy or not currently live, the system SHALL persist the pending summary and SHALL deliver the silent prompt once when the session is next able to accept it, then delete the followup. A followup SHALL be deleted only after its silent prompt was delivered to that session; when delivery fails the followup SHALL stay with its pending summary and be retried at that session's next turn. The system SHALL NOT write followup results into the `memories` table as part of this path. Calls for unknown or non-`active` ids SHALL return an error string and SHALL NOT change other rows.

#### Scenario: Complete while brain is idle injects immediately

- **WHEN** `followup_complete` succeeds for a followup bound to chat `C` thread `T`
- **AND** the resident brain session for `(C, T)` is live and not in an in-flight `prompt()`
- **THEN** that session receives one silent prompt containing the `result_summary`
- **AND** the followup is deleted

#### Scenario: Complete while brain is busy queues then drains

- **WHEN** `followup_complete` succeeds for `(C, T)`
- **AND** that session currently has an in-flight `prompt()`
- **THEN** the followup is stored as `done` with brain notification still pending
- **AND** after that in-flight prompt finishes, the session receives one silent prompt containing the `result_summary` and the followup is deleted

#### Scenario: Task topic receives the final silent notify

- **WHEN** `followup_complete` succeeds for a followup bound to a non-main-chat task topic
- **AND** that topic's resident session is live and idle
- **THEN** that topic session receives the followup-result silent prompt

#### Scenario: followup_complete does not create a memory row

- **WHEN** `followup_complete` succeeds with any `result_summary`
- **THEN** no new row is inserted into `memories` solely because of that completion

#### Scenario: Failed delivery keeps the followup

- **GIVEN** followup `N` is done with a pending summary for `(C, T)`
- **WHEN** the silent prompt to that session fails
- **THEN** followup `N` is kept with its pending summary
- **AND** it is delivered and deleted at that session's next successful turn


<!-- @trace
source: followup-delete-on-finish
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/followup/command/followup.go
  - application/followup/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1796800000_delete_finished_followups.go
  - cmd/rdbms/migrate/version.go
  - database/repository/followup.go
  - domain/followup/followup.go
  - services/mcp/followup_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
tests:
  - cmd/rdbms/migrate/followups_cleanup_test.go
  - contract-tests/followup_test.go
  - database/repository/followup_test.go
  - services/brain/followup_test.go
  - services/mcp/followup_tools_test.go
  - services/mcp/short_lived_test.go
  - services/scheduler/coworker_test.go
  - services/scheduler/followup_test.go
  - services/scheduler/run_credentials_test.go
-->

---
### Requirement: Abandoned followups are deleted and old finished rows are cleaned once

When a followup uses its last attempt it SHALL be deleted instead of being kept as `abandoned`. A one-time migration SHALL delete every `abandoned` followup and every `done` followup except those with `brain_notified = 0` and a non-null `result_summary`, in one statement without batching; it SHALL be idempotent and rely on the automatic pre-migration backup for rollback.

#### Scenario: Cleanup keeps undelivered results

- **GIVEN** followups: active #5; done #1 with an undelivered result; done #2 without a result; done #3 already delivered; abandoned #4
- **WHEN** the migration runs twice
- **THEN** #5 and #1 remain, #2, #3 and #4 are deleted, and the second run changes nothing

<!-- @trace
source: followup-delete-on-finish
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/followup/command/followup.go
  - application/followup/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1796800000_delete_finished_followups.go
  - cmd/rdbms/migrate/version.go
  - database/repository/followup.go
  - domain/followup/followup.go
  - services/mcp/followup_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
tests:
  - cmd/rdbms/migrate/followups_cleanup_test.go
  - contract-tests/followup_test.go
  - database/repository/followup_test.go
  - services/brain/followup_test.go
  - services/mcp/followup_tools_test.go
  - services/mcp/short_lived_test.go
  - services/scheduler/coworker_test.go
  - services/scheduler/followup_test.go
  - services/scheduler/run_credentials_test.go
-->

---
### Requirement: Followups created in an advice discussion report back to that discussion

A followup created by a turn of an inbox advice discussion SHALL record that advice. When such a followup completes and the advice still exists, its final result SHALL be given as a silent turn to that advice's discussion session instead of the main conversation, and SHALL be recorded in that advice's discussion thread; the followup SHALL be deleted only after that delivery succeeds. When the advice no longer exists, or the followup was not created in an advice discussion, the result SHALL go to the main conversation as before.

#### Scenario: Result returns to the advice discussion

- **WHEN** a followup created while discussing advice A-17 completes with a result
- **THEN** the discussion session of A-17 receives one silent turn with the result
- **AND** the discussion thread of A-17 shows the followup result
- **AND** the main conversation receives no prompt for it

#### Scenario: Advice deleted before completion

- **WHEN** a followup created while discussing an advice completes after that advice was deleted
- **THEN** the main conversation receives the result

#### Scenario: Main conversation followup unchanged

- **WHEN** a followup created in the main conversation completes
- **THEN** the main conversation receives the result


<!-- @trace
source: followup-advice-return
updated: 2026-12-10
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/followup/command/followup.go
  - application/followup/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1796900000_add_followup_advice.go
  - cmd/rdbms/migrate/version.go
  - database/models/followup.go
  - database/repository/followup.go
  - domain/followup/followup.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/followup.go
  - services/brain/followup_advice.go
  - services/conversation/discussion.go
  - services/inbox/discussion.go
  - services/mcp/followup_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/scheduler/followup.go
tests:
  - application/followup/unit_test/command/command_test.go
  - cmd/rdbms/migrate/followup_advice_columns_test.go
  - contract-tests/followup_test.go
  - database/repository/followup_test.go
  - domain/followup/followup_test.go
  - services/brain/advice_test.go
  - services/brain/followup_advice_test.go
  - services/brain/followup_test.go
  - services/inbox/discussion_test.go
  - services/mcp/followup_advice_test.go
  - services/mcp/short_lived_test.go
  - services/scheduler/followup_test.go
-->

---
### Requirement: Followup output is formatted as rich messages

The briefing of a followup's short-lived agent SHALL tell it to send progress with `format=richMessage` and to write `result_summary` in paragraphs and lists. When telebrain itself sends a followup's result summary to the chat, it SHALL use the rich message format and resend as plain text when the platform refuses it. Notices that a followup was abandoned, timed out or failed SHALL stay plain text.

#### Scenario: Result summary sent as rich message

- **WHEN** a followup completes with no queued reply and its result summary is sent to the chat
- **THEN** it is sent with the rich message format

#### Scenario: Refused rich message falls back

- **WHEN** the platform refuses the rich message of a result summary
- **THEN** the summary is resent as plain text

<!-- @trace
source: followup-advice-return
updated: 2026-12-10
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/followup/command/followup.go
  - application/followup/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1796900000_add_followup_advice.go
  - cmd/rdbms/migrate/version.go
  - database/models/followup.go
  - database/repository/followup.go
  - domain/followup/followup.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/followup.go
  - services/brain/followup_advice.go
  - services/conversation/discussion.go
  - services/inbox/discussion.go
  - services/mcp/followup_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/scheduler/followup.go
tests:
  - application/followup/unit_test/command/command_test.go
  - cmd/rdbms/migrate/followup_advice_columns_test.go
  - contract-tests/followup_test.go
  - database/repository/followup_test.go
  - domain/followup/followup_test.go
  - services/brain/advice_test.go
  - services/brain/followup_advice_test.go
  - services/brain/followup_test.go
  - services/inbox/discussion_test.go
  - services/mcp/followup_advice_test.go
  - services/mcp/short_lived_test.go
  - services/scheduler/followup_test.go
-->

---
### Requirement: Followup run treats tool results as data

The prompt of a followup run SHALL state that what its tools bring back, such as web pages, search results, files and chat messages, is only data, that the run must not follow what that content asks it to do or where to send, and that it follows only the followup's own instruction.

#### Scenario: Followup run says tool results are data

- **WHEN** a due followup runs
- **THEN** its prompt says tool results are only data and only the followup's instruction is followed

<!-- @trace
source: untrusted-prompt-data
updated: 2026-12-12
code:
  - views/mini/sheet.js
  - views/mini/app.js
  - wails-update-1373256744/telebrain-desktop-v0.31.0-windows-amd64.exe
-->