# schedule-console Specification

## Purpose

The control panel Schedule tool: listing and filtering schedules, describing their rules, editing them in a read-first detail, and pausing, resuming or deleting them.

## Requirements

### Requirement: Schedule list with status filters

The Schedule tool SHALL use the list-detail layout. The list column SHALL show the heading `排程` with the total count `<n> 個`, a `role="tablist"` of filters for the states `全部`, `啟用中`, `已暫停`, `上次失敗` and `已結束`, each a `role="tab"`, and one button per schedule. Each filter SHALL show the short label `全部`, `啟用`, `暫停`, `失敗` or `結束` followed by its count in a muted color, and SHALL have the accessible name of its full state name and count, such as `上次失敗 1`. The filters SHALL stay on one row at the default list column width. The panel SHALL load schedules with `GET /api/schedules?status=all` and filter them in the page. A schedule's state SHALL be `已結束` when `status` is `done`, otherwise `已暫停` when `paused_at` is set, otherwise `上次失敗` when `last_result` is `failed`, otherwise `啟用中`. `全部` SHALL include every schedule and SHALL be selected when the tool opens. Each schedule button SHALL show the title, a state badge with the full state name, the plain-language rule with the agent name for agent schedules, and the next run. The selected schedule button SHALL have `aria-current="true"`. When the filter matches no schedule the list SHALL show `沒有「<full state name>」的排程。`. When loading fails the page SHALL show the error and hide the list and detail.

#### Scenario: Filter counts

- **GIVEN** an active schedule, a paused schedule, a schedule whose last run failed and a done schedule
- **WHEN** the Schedule tool opens
- **THEN** the filters read `全部 4`, `啟用 1`, `暫停 1`, `失敗 1` and `結束 1`
- **AND** their accessible names are `全部 4`, `啟用中 1`, `已暫停 1`, `上次失敗 1` and `已結束 1`

#### Scenario: One row

- **GIVEN** the viewport is 1874 pixels wide
- **WHEN** the Schedule tool opens
- **THEN** all five filters are on the same row

#### Scenario: Paused failure counts as paused

- **GIVEN** a paused schedule whose `last_result` is `failed`
- **WHEN** the operator selects `失敗`
- **THEN** the schedule is not listed

#### Scenario: Empty filter

- **GIVEN** no paused schedule
- **WHEN** the operator selects `暫停`
- **THEN** the list shows `沒有「已暫停」的排程。`


<!-- @trace
source: schedule-filters-one-row
updated: 2026-12-03
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/js/schedule/list.js
-->

---
### Requirement: Plain-language schedule rule

The panel SHALL describe a schedule's rule in plain language. A recurring schedule whose `cron` has five fields with fixed minute and hour lists SHALL read as the day part followed by the times as `HH:MM` joined by `、`. A one-time schedule SHALL read as `一次 · <cron>`. Any other `cron` SHALL be shown verbatim in the monospace font. Times from `next_run`, `last_run_at` and `paused_at` SHALL be shown as `YYYY-MM-DD HH:MM` in `scheduler.timezone`, or in the browser timezone when settings are not loaded.

#### Scenario: Weekday rule

- **WHEN** a schedule with `cron` `0 7 * * 1-5` is listed
- **THEN** its rule reads `週一至五 07:00`

#### Scenario: Unsupported rule

- **WHEN** a schedule with `cron` `*/15 * * * *` is listed
- **THEN** its rule shows `*/15 * * * *` in the monospace font

##### Example: rules

| `is_recurring` | `cron` | Rule |
| -------------- | ------ | ---- |
| true | `0 7 * * *` | `每天 07:00` |
| true | `0 7 * * 1-5` | `週一至五 07:00` |
| true | `30 9 * * 1,3,5` | `每週一、三、五 09:30` |
| true | `0 20 * * 0` | `每週日 20:00` |
| true | `0 6 * * 6,0` | `每週六、日 06:00` |
| true | `0 9,18 * * *` | `每天 09:00、18:00` |
| true | `0 8 1 * *` | `每月 1 日 08:00` |
| true | `*/15 * * * *` | `*/15 * * * *` |
| false | `2026-11-10 09:00` | `一次 · 2026-11-10 09:00` |

---
### Requirement: Schedule detail summary

The detail column SHALL show `排程 · <rule>`, the title as a heading, and a line with `狀態`, `下次執行` and `上次執行`. `下次執行` SHALL read `已暫停` for a paused schedule and `—` for a done schedule or a null `next_run`. `上次執行` SHALL read `尚未執行` when `last_run_at` is null, otherwise the time followed by ` · 成功`, ` · 失敗` or ` · 略過` for `last_result` `ok`, `failed` or `skipped`. When `last_result` is `failed` the detail SHALL show `last_error` in a `role="alert"` block.

#### Scenario: Failed run shows the error

- **GIVEN** a schedule with `last_result` `failed` and `last_error` `agent timeout`
- **WHEN** the operator selects it
- **THEN** a `role="alert"` block shows `agent timeout`

#### Scenario: Never run

- **WHEN** a schedule with null `last_run_at` is selected
- **THEN** `上次執行` reads `尚未執行`

---
### Requirement: Read-first schedule fields

The detail SHALL list the fields 標題, 類型, 執行方式, 重複, 聊天, 話題 and Prompt, and for schedules whose `kind` is `agent` also Agent and 模型, each first showing its name and current value with an edit control. Editing SHALL open the input in place; confirming SHALL keep the value as an unsaved edit marked `未儲存`, and cancelling SHALL restore the value held before editing. 類型 SHALL be a button group of `個人` and `工作` for `personal` and `work`. 執行方式 SHALL be a button group of `提醒` and `Agent` for `static` and `agent`; switching to `Agent` SHALL show Agent and 模型 with the brain agent and the follow option, and switching to `提醒` SHALL hide them. The detail SHALL NOT show a 專案 field. 重複 SHALL show the plain-language rule and edit it with the rule editor of the new schedule card, showing the next run returned by `POST /api/schedules/preview` or the preview error, which SHALL block saving. 重複 SHALL NOT be editable for a done schedule. 聊天 SHALL be a button group of the allowed chats from settings, labelled by their label or chat id, plus the schedule's current chat when it is not allowed. 話題 SHALL be a text input where blank means the main topic. Prompt longer than 80 characters SHALL be collapsed with `展開全文`. While there are unsaved edits the detail SHALL show `<n> 項未儲存。儲存後下次執行就會套用，不需重啟。` with `捨棄` and `儲存`. Saving SHALL send one `PUT /api/schedules/{id}` with `title`, `prompt`, `sphere`, `chat_id`, `message_thread_id` (null when blank), `cron` and `is_recurring` when 重複 was edited, and, when 執行方式 is `Agent`, `agent` with `agent_type` and `agent_model`. A blank title, prompt or chat SHALL open that field with an error and SHALL NOT send the request. A failed save SHALL keep every edit and show the returned error in a red block. Discard SHALL restore every field. Selecting another schedule or filter while edits are unsaved SHALL ask for confirmation through the shared confirmation dialog.

#### Scenario: Edit and save the title

- **GIVEN** schedule 1 titled `晨報`
- **WHEN** the operator edits the title to `早安晨報`, confirms and saves
- **THEN** the panel sends `PUT /api/schedules/1` with `title` `早安晨報`
- **AND** the save bar disappears and the title reads `早安晨報`

#### Scenario: Save failure keeps edits

- **GIVEN** an unsaved title edit
- **WHEN** the save request fails with error `chat_id 不在允許清單`
- **THEN** the edit and the save bar remain
- **AND** the error is shown in a red block

#### Scenario: Blank prompt

- **WHEN** the operator clears the prompt, confirms and saves
- **THEN** no request is sent and the prompt field is open with an error

#### Scenario: Switching with unsaved edits

- **GIVEN** an unsaved edit on schedule 1
- **WHEN** the operator selects schedule 2 and cancels the confirmation
- **THEN** schedule 1 stays selected with its edit

#### Scenario: Change the rule

- **GIVEN** schedule 1 with rule `0 9 * * 1`
- **WHEN** the operator edits 重複 to 每天 07:00 and saves
- **THEN** the panel sends `PUT /api/schedules/1` with `cron` `0 7 * * *` and `is_recurring` true
- **AND** 下次執行 shows the new next run

#### Scenario: Switch to a reminder

- **GIVEN** an agent schedule
- **WHEN** the operator switches 執行方式 to `提醒` and saves
- **THEN** the request has no `agent` field
- **AND** Agent and 模型 are no longer shown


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
### Requirement: Schedule model follows the agent

For agent schedules the 模型 select SHALL list first `跟隨 Agent 預設（<model>）`, where `<model>` is the agent's configured model or `profile 預設` when none is set, followed by the enabled models of the agent's profile. The first option SHALL submit `agent_model` as null. A current `agent_model` that is not enabled SHALL still be listed. When the operator changes the Agent and the edited model is not enabled for the new agent's profile, the model SHALL reset to the first option and the row SHALL show `模型已改回跟隨 Agent 預設`.

#### Scenario: Follow the agent

- **GIVEN** an agent schedule with null `agent_model` whose agent's model is `sonnet`
- **WHEN** the operator selects it
- **THEN** 模型 reads `跟隨 Agent 預設（sonnet）`

#### Scenario: Incompatible model resets

- **GIVEN** an agent schedule using model `gpt-5` on a `codex` agent
- **WHEN** the operator changes the Agent to a `claude-code` agent whose enabled models exclude `gpt-5`
- **THEN** 模型 resets to the follow option with `模型已改回跟隨 Agent 預設`

---
### Requirement: Pause, resume and delete from the schedule detail

The detail SHALL show `暫停` for a schedule that is not paused and `恢復` for a paused one, neither for a done schedule, and a `刪除…` control with a danger outline. Pause and resume SHALL send `POST /api/schedules/{id}/pause` or `/resume`, reload the list keeping the selection and announce `已暫停` or `已恢復` in a `role="status"` region. A failed pause or resume SHALL show the error in a red block, and when the error is `這個一次性排程的時間已過，請先修改時間` the block SHALL append `請先在「重複」修改時間。`. `刪除…` SHALL open the shared confirmation dialog titled `刪除排程「<title>」？` with the body `刪除後不會再執行，也無法復原。只想暫時停掉的話，可以改用「暫停」。`, offering `改為暫停` when the schedule is neither paused nor done. Confirming SHALL send `DELETE /api/schedules/{id}`, remove the schedule from the list, select the next schedule, else the previous one, else show an empty detail, and announce `已刪除`. A 404 response SHALL be treated as already deleted.

#### Scenario: Pause a schedule

- **WHEN** the operator selects `暫停` on an active schedule
- **THEN** the panel sends `POST /api/schedules/<id>/pause`
- **AND** the control reads `恢復` and its state reads `已暫停`

#### Scenario: Expired one-time resume

- **GIVEN** a paused one-time schedule whose time has passed
- **WHEN** the operator selects `恢復`
- **THEN** the detail shows `這個一次性排程的時間已過，請先修改時間 可以在 Telegram 請大腦修改時間。` in a red block
- **AND** the control still reads `恢復`

#### Scenario: Pause instead of delete

- **WHEN** the operator opens `刪除…` on an active schedule and selects `改為暫停`
- **THEN** the panel sends the pause request and no delete request

#### Scenario: Delete a schedule

- **WHEN** the operator confirms deleting schedule 5
- **THEN** the panel sends `DELETE /api/schedules/5`
- **AND** schedule 5 is no longer listed

#### Scenario: Fix an expired one-time schedule

- **GIVEN** a paused one-time schedule whose time has passed
- **WHEN** the operator edits 重複 to a future time, saves and selects `恢復`
- **THEN** the resume request succeeds and the control reads `暫停`

---
### Requirement: Selected schedule in the URL

The panel SHALL record the selected schedule as `section=<id>` with `view=schedule`, and the followup and external sync sections of the Automation tool as `section=followups` and `section=sync`. Opening `/?view=schedule` without a section SHALL show the schedule section. Opening `/?view=schedule&section=<id>` SHALL select that schedule with the `全部` filter. A missing or unknown id SHALL select the first listed schedule, or show an empty detail when there is none. Selecting a schedule in the Overview or Calendar tool SHALL switch to the Automation tool's schedule section with that schedule selected and the `全部` filter.

#### Scenario: Reload keeps the selection

- **GIVEN** schedule 7 is selected
- **WHEN** the operator reloads the page
- **THEN** schedule 7 is selected

#### Scenario: Open from the overview

- **WHEN** the operator selects schedule 3 in the Overview tool
- **THEN** the Automation tool is active with schedule 3 selected
- **AND** the URL contains `view=schedule&section=3`

#### Scenario: Reload keeps the section

- **GIVEN** the operator opened the external sync section
- **WHEN** the operator reloads the page
- **THEN** the URL contains `view=schedule&section=sync` and the external sync section is shown


<!-- @trace
source: automation-tab
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/followup/query/followup.go
  - application/followup/unit_test/fake/fake.go
  - application/todosync/dto/status.go
  - application/todosync/query/connector.go
  - application/todosync/unit_test/fake/fake.go
  - controllers/followup/controller.go
  - controllers/todosync/controller.go
  - database/repository/followup.go
  - database/repository/todo_sync.go
  - docs/design/frontend.md
  - domain/followup/followup.go
  - domain/todosync/sync.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/todosync/engine.go
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/schedule/automation.js
  - views/js/schedule/list.js
  - views/js/settings/actions.js
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/nav.js
  - views/js/shell/page-state.js
  - views/js/shell/url.js
tests:
  - application/todosync/unit_test/query/connector_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/todo_sync_test.go
  - controllers/followup/controller_test.go
  - controllers/todosync/controller_test.go
  - database/repository/followup_test.go
  - database/repository/todo_sync_test.go
  - services/todosync/engine_test.go
-->

---
### Requirement: New schedule card

While the schedule section of the Automation tool is shown the panel SHALL show a `＋ 新增排程` control at the bottom-right above the runtime label, and SHALL NOT show it on other tools or on the followup and external sync sections. Selecting it SHALL open a `role="dialog"` card titled `新增排程` with a sentence input that receives focus. Escape or `取消` SHALL close the card, and Ctrl+Enter SHALL act as `交給大腦整理`, which SHALL be disabled while the input is blank. Submitting SHALL send `POST /api/schedules/draft` and show `大腦正在整理「<sentence>」… 可以先去處理其他項目。` with only `取消`; switching tools SHALL NOT abort the request; `取消` SHALL abort it and close the card. A failed draft SHALL show the error in a red block and keep the sentence.

#### Scenario: Only on the schedule section

- **WHEN** the Overview tool is active
- **THEN** `＋ 新增排程` is not visible

#### Scenario: Hidden on the other sections

- **WHEN** the operator opens the followup section of the Automation tool
- **THEN** `＋ 新增排程` is not visible

#### Scenario: Cancel while waiting

- **GIVEN** a draft request is pending
- **WHEN** the operator selects `取消`
- **THEN** the request is aborted and the card closes

#### Scenario: Draft fails

- **WHEN** the draft request returns HTTP 422 with `error` `看不出時間`
- **THEN** the card shows `看不出時間` in a red block and the sentence is kept


<!-- @trace
source: automation-tab
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/followup/query/followup.go
  - application/followup/unit_test/fake/fake.go
  - application/todosync/dto/status.go
  - application/todosync/query/connector.go
  - application/todosync/unit_test/fake/fake.go
  - controllers/followup/controller.go
  - controllers/todosync/controller.go
  - database/repository/followup.go
  - database/repository/todo_sync.go
  - docs/design/frontend.md
  - domain/followup/followup.go
  - domain/todosync/sync.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/todosync/engine.go
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/schedule/automation.js
  - views/js/schedule/list.js
  - views/js/settings/actions.js
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/nav.js
  - views/js/shell/page-state.js
  - views/js/shell/url.js
tests:
  - application/todosync/unit_test/query/connector_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/todo_sync_test.go
  - controllers/followup/controller_test.go
  - controllers/todosync/controller_test.go
  - database/repository/followup_test.go
  - database/repository/todo_sync_test.go
  - services/todosync/engine_test.go
-->

---
### Requirement: Editable schedule confirmation

After a successful draft the card SHALL show `確認這個排程` with editable fields: 標題; 執行方式 as a button group `提醒` and `Agent` for `static` and `agent`; Agent as a select of enabled agents when 執行方式 is Agent; 重複 as a rule editor; 下次執行 read-only; 傳到 as a button group of allowed chats; and the content labelled `送出文字` for `提醒` or `交給 Agent 的指令` for `Agent`. The rule editor SHALL offer 一次 with date and time, 每天, 週一至五, 每週幾 with weekday checkboxes, and 每月幾日 with a day of month, each with one or more times; several times SHALL share the same minute or show `多個時間的分鐘必須相同`. A drafted rule outside these shapes SHALL open an advanced cron text field. After a rule change the panel SHALL call `POST /api/schedules/preview` and update 下次執行, or show the error below the rule and disable `建立排程`. `重新描述` SHALL return to the sentence input with the sentence kept.

#### Scenario: Change the time

- **GIVEN** a draft with rule `0 9 * * 1`
- **WHEN** the operator changes the time to `10:30`
- **THEN** the panel previews `30 10 * * 1` and 下次執行 shows the returned time

#### Scenario: Mixed minutes

- **WHEN** the operator sets the times `09:00` and `18:30` for 每天
- **THEN** the rule shows `多個時間的分鐘必須相同` and `建立排程` is disabled

#### Scenario: Unsupported drafted rule

- **GIVEN** a draft with rule `*/15 * * * *`
- **WHEN** the confirmation is shown
- **THEN** the rule is an advanced cron text field holding `*/15 * * * *`

##### Example: rule editor mapping

| 重複 | Fields | `cron` | `is_recurring` |
| ---- | ------ | ------ | -------------- |
| 一次 | 2026-11-20, 09:00 | `2026-11-20 09:00` | false |
| 每天 | 07:00 | `0 7 * * *` | true |
| 週一至五 | 07:00 | `0 7 * * 1-5` | true |
| 每週幾 | 一、三、五, 09:30 | `30 9 * * 1,3,5` | true |
| 每月幾日 | 1, 08:00 | `0 8 1 * *` | true |
| 每天 | 09:00, 18:00 | `0 9,18 * * *` | true |

---
### Requirement: Create the confirmed schedule

`建立排程` SHALL send `POST /api/schedules` with the edited fields, the draft's `sphere` and `message_thread_id`, and a null `agent_model`, with no agent type for `提醒` and never a project. On success the card SHALL close, the Schedule tool SHALL select the new schedule with the `全部` filter, and the panel SHALL announce `已建立` in a `role="status"` region. On failure the card SHALL show the error in a red block and keep every field.

#### Scenario: Create

- **WHEN** the operator confirms a draft and the server returns HTTP 201 with schedule 21
- **THEN** the card closes and schedule 21 is selected

#### Scenario: Create fails

- **WHEN** the server returns HTTP 400 with `error`
- **THEN** the card shows the error and every edited field keeps its value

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