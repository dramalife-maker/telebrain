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

The telebrain MCP server SHALL expose `followup_add`, `followup_list`, and `followup_cancel`. `followup_add` SHALL require non-empty `title`, `prompt`, `chat_id`, and a catalog-valid `agent_type`; it SHALL accept optional `message_thread_id`, `interval_seconds` (default 300, minimum 60), `project`, and `agent_model`. On success it SHALL set `next_run` to approximately now plus `interval_seconds` and `attempt_count` to 0. `followup_list` SHALL return followup rows only. `followup_cancel` SHALL mark an `active` followup as cancelled or done-equivalent so it is no longer due; unknown ids SHALL return an error string without affecting other rows. These tool names SHALL be included in the brain tool allowlist and permission-title generation.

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
- **THEN** followup `N` is no longer selected as due by the followup runner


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
### Requirement: Due followups run a fresh short-lived agent

When the followup runner selects an `active` row whose `next_run` is due, the system SHALL open a new catalog-agent ACP session for that row's `agent_type` (with optional model/project overrides), SHALL apply bypass-permission execution arguments, SHALL attach the telebrain built-in MCP server via hybrid `mcp_servers`, SHALL NOT resume a prior followup or brain session, and SHALL prompt with the stored followup `prompt` (including enough context for the agent to identify the followup id for completion). The runner SHALL NOT hold the resident brain session lock for the target `(chat_id, message_thread_id)` while only waiting for the followup's future `next_run`. Intermediate progress updates to the user SHALL be delivered through the agent's normal reply channel tools (such as `send_message`) to the followup's bound chat/thread, and SHALL NOT be silent-injected into the resident brain session.

#### Scenario: A due followup opens a fresh agent with telebrain MCP attached

- **WHEN** an `active` followup becomes due
- **THEN** the system starts one new agent session for that followup's `agent_type`
- **AND** the session open includes the telebrain built-in server in `mcp_servers`
- **AND** the resident brain session for that chat/thread is not kept busy solely because the followup was waiting to become due

#### Scenario: Intermediate progress does not notify the brain session

- **WHEN** a followup agent sends a progress update to Telegram during an attempt that does not complete the followup
- **THEN** the resident brain session for that conversation does not receive a followup-result silent prompt for that progress text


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

The telebrain MCP server SHALL expose `followup_complete` that accepts a followup id and a non-empty `result_summary`. When invoked for an `active` followup, the system SHALL mark that followup `done`, SHALL ensure the bound chat/thread receives a final user-visible result (using the agent's already-relayed reply if present, otherwise sending `result_summary`), and SHALL deliver exactly one followup-result silent prompt containing `result_summary` to the resident brain session for that exact `(chat_id, message_thread_id)`, including non-main-chat task topics. If that brain session is live and not holding an in-flight `prompt()` lock, the silent prompt SHALL be delivered immediately. If the session is busy or not currently live, the system SHALL persist the pending summary and SHALL deliver the silent prompt once when the session is next able to accept it, then record that brain notification as done. The system SHALL NOT write followup results into the `memories` table as part of this path. Calls for unknown or non-`active` ids SHALL return an error string and SHALL NOT change other rows.

#### Scenario: Complete while brain is idle injects immediately

- **WHEN** `followup_complete` succeeds for a followup bound to chat `C` thread `T`
- **AND** the resident brain session for `(C, T)` is live and not in an in-flight `prompt()`
- **THEN** that session receives one silent prompt containing the `result_summary`
- **AND** the followup status is `done`

#### Scenario: Complete while brain is busy queues then drains

- **WHEN** `followup_complete` succeeds for `(C, T)`
- **AND** that session currently has an in-flight `prompt()`
- **THEN** the followup is stored as `done` with brain notification still pending
- **AND** after that in-flight prompt finishes, the session receives one silent prompt containing the `result_summary`

#### Scenario: Task topic receives the final silent notify

- **WHEN** `followup_complete` succeeds for a followup bound to a non-main-chat task topic
- **AND** that topic's resident session is live and idle
- **THEN** that topic session receives the followup-result silent prompt

#### Scenario: followup_complete does not create a memory row

- **WHEN** `followup_complete` succeeds with any `result_summary`
- **THEN** no new row is inserted into `memories` solely because of that completion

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