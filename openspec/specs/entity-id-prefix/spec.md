# entity-id-prefix Specification

## Purpose

對人與 AI 顯示的實體編號帶一個字母前綴，讓不同類型的編號在對話中不會混淆；資料庫 id 維持整數。

## Requirements

### Requirement: Entity ids are shown with a one-letter prefix

Wherever telebrain shows the id of a todo, schedule, inbox advice, followup, memory or project to the owner or to an AI — MCP tool results, Telegram cards and messages, prompts given to an AI, the control console and the Mini App — it SHALL show the id as an uppercase letter, a hyphen and the integer: `T` for todos, `S` for schedules, `A` for inbox advice, `F` for followups, `M` for memories and `P` for projects. Stored ids and HTTP API id fields SHALL remain integers (or digit-only strings for `todo_ref`). JSON integer fields an AI returns to telebrain, Telegram callback data and heartbeat checklist item numbers SHALL NOT change.

#### Scenario: Todo list line uses the prefix

- **WHEN** an AI calls `mytodo_list` and todo 42 is listed
- **THEN** its line starts with `T-42`

#### Scenario: Several todos for one advice

- **WHEN** an inbox advice is linked to todos 12 and 15
- **THEN** its todo label reads `T-15 等 2 筆` or lists `T-12`, `T-15`, never `#12`

#### Scenario: Console and Mini App show the same id as the AI

- **WHEN** the owner opens advice 17 in the console or the Mini App
- **THEN** the advice is labelled `A-17`


<!-- @trace
source: entity-id-prefix
updated: 2026-12-10
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice.go
  - contract-tests/harness/heartbeat.go
  - contract-tests/harness/inbox.go
  - contract-tests/harness/schedule.go
  - docs/design/frontend.md
  - domain/command/command.go
  - domain/entityref/entityref.go
  - domain/followup/followup.go
  - domain/heartbeat/preset.go
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_format.go
  - domain/inbox/habit_analysis.go
  - domain/memory/details.go
  - domain/memory/memory.go
  - domain/project/project.go
  - domain/schedule/lifecycle.go
  - domain/schedule/schedule.go
  - scripts/test-views.cjs
  - services/conversation/commands.go
  - services/inbox/advice.go
  - services/inbox/advice_close.go
  - services/inbox/advice_reeval.go
  - services/inbox/autoask.go
  - services/inbox/telegram.go
  - services/mcp/advice_tools.go
  - services/mcp/card.go
  - services/mcp/coworker.go
  - services/mcp/entity_ids.go
  - services/mcp/followup_tools.go
  - services/mcp/general_tools.go
  - services/mcp/memory_tools.go
  - services/mcp/schedule_tools.go
  - services/mcp/server.go
  - services/mcp/todo_tools.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
  - views/index.html
  - views/js/shared/entity-ref.js
  - views/mini/index.html
tests:
  - contract-tests/batch9_helpers_test.go
  - contract-tests/entity_id_prefix_test.go
  - contract-tests/followup_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/inbox_advice_test.go
  - contract-tests/inbox_advice_todo_test.go
  - contract-tests/mcp_todos_test.go
  - contract-tests/memory_test.go
  - contract-tests/project_tools_test.go
  - contract-tests/schedule_data_test.go
  - contract-tests/schedule_exec_test.go
  - controllers/project/controller_test.go
  - database/repository/advice_multi_todo_test.go
  - database/repository/inbox_advice_accept_test.go
  - domain/command/command_test.go
  - domain/entityref/entityref_test.go
  - domain/followup/followup_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_format_test.go
  - domain/inbox/advice_related_test.go
  - domain/inbox/habit_analysis_test.go
  - domain/memory/memory_test.go
  - domain/project/project_test.go
  - domain/schedule/schedule_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_test.go
  - services/brain/reload_test.go
  - services/brain/switch_agent_test.go
  - services/conversation/commands_test.go
  - services/heartbeat/presets_test.go
  - services/inbox/advice_buttons_test.go
  - services/inbox/advice_close_test.go
  - services/inbox/advice_test.go
  - services/inbox/autoask_test.go
  - services/inbox/telegram_test.go
  - services/mcp/advice_tools_test.go
  - services/mcp/card_test.go
  - services/mcp/entity_ids_test.go
  - services/mcp/followup_tools_test.go
  - services/mcp/general_tools_test.go
  - services/mcp/memory_notice_test.go
  - services/mcp/memory_tools_test.go
  - services/mcp/schedule_guard_test.go
  - services/mcp/schedule_tools_test.go
  - services/mcp/server_test.go
  - services/mcp/short_lived_test.go
  - services/mcp/todo_tools_test.go
  - services/scheduler/files_test.go
  - services/scheduler/followup_test.go
  - services/scheduler/scheduler_test.go
  - services/scheduler/unattended_test.go
-->

---
### Requirement: Id inputs accept prefixed and bare forms

Every MCP tool argument that takes one of these ids, and `/remember update|remove`, SHALL accept the prefixed form in either letter case, `#N`, a digit string and a JSON integer. When the input carries a different type's letter or is not a positive integer, the tool SHALL reply with an `錯誤：` message naming the expected type and SHALL NOT act.

#### Scenario: Prefixed todo id

- **WHEN** an AI calls `mytodo_complete` with `todo_id` `"T-42"`
- **THEN** todo 42 is completed

#### Scenario: Legacy forms still work

- **WHEN** an AI calls `mytodo_complete` with `todo_id` `42`, `"42"` or `"#42"`
- **THEN** todo 42 is completed

#### Scenario: Wrong prefix is rejected

- **WHEN** an AI calls `mytodo_complete` with `todo_id` `"S-3"`
- **THEN** the reply starts with `錯誤：` and says S-3 is a schedule id and a todo id (T-…) is expected
- **AND** no todo changes

#### Scenario: Ids given in prompts round-trip

- **WHEN** a followup prompt tells the agent to call `followup_complete` with `followup_id=F-4` and the agent does so
- **THEN** followup 4 is completed


<!-- @trace
source: entity-id-prefix
updated: 2026-12-10
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice.go
  - contract-tests/harness/heartbeat.go
  - contract-tests/harness/inbox.go
  - contract-tests/harness/schedule.go
  - docs/design/frontend.md
  - domain/command/command.go
  - domain/entityref/entityref.go
  - domain/followup/followup.go
  - domain/heartbeat/preset.go
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_format.go
  - domain/inbox/habit_analysis.go
  - domain/memory/details.go
  - domain/memory/memory.go
  - domain/project/project.go
  - domain/schedule/lifecycle.go
  - domain/schedule/schedule.go
  - scripts/test-views.cjs
  - services/conversation/commands.go
  - services/inbox/advice.go
  - services/inbox/advice_close.go
  - services/inbox/advice_reeval.go
  - services/inbox/autoask.go
  - services/inbox/telegram.go
  - services/mcp/advice_tools.go
  - services/mcp/card.go
  - services/mcp/coworker.go
  - services/mcp/entity_ids.go
  - services/mcp/followup_tools.go
  - services/mcp/general_tools.go
  - services/mcp/memory_tools.go
  - services/mcp/schedule_tools.go
  - services/mcp/server.go
  - services/mcp/todo_tools.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
  - views/index.html
  - views/js/shared/entity-ref.js
  - views/mini/index.html
tests:
  - contract-tests/batch9_helpers_test.go
  - contract-tests/entity_id_prefix_test.go
  - contract-tests/followup_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/inbox_advice_test.go
  - contract-tests/inbox_advice_todo_test.go
  - contract-tests/mcp_todos_test.go
  - contract-tests/memory_test.go
  - contract-tests/project_tools_test.go
  - contract-tests/schedule_data_test.go
  - contract-tests/schedule_exec_test.go
  - controllers/project/controller_test.go
  - database/repository/advice_multi_todo_test.go
  - database/repository/inbox_advice_accept_test.go
  - domain/command/command_test.go
  - domain/entityref/entityref_test.go
  - domain/followup/followup_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_format_test.go
  - domain/inbox/advice_related_test.go
  - domain/inbox/habit_analysis_test.go
  - domain/memory/memory_test.go
  - domain/project/project_test.go
  - domain/schedule/schedule_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_test.go
  - services/brain/reload_test.go
  - services/brain/switch_agent_test.go
  - services/conversation/commands_test.go
  - services/heartbeat/presets_test.go
  - services/inbox/advice_buttons_test.go
  - services/inbox/advice_close_test.go
  - services/inbox/advice_test.go
  - services/inbox/autoask_test.go
  - services/inbox/telegram_test.go
  - services/mcp/advice_tools_test.go
  - services/mcp/card_test.go
  - services/mcp/entity_ids_test.go
  - services/mcp/followup_tools_test.go
  - services/mcp/general_tools_test.go
  - services/mcp/memory_notice_test.go
  - services/mcp/memory_tools_test.go
  - services/mcp/schedule_guard_test.go
  - services/mcp/schedule_tools_test.go
  - services/mcp/server_test.go
  - services/mcp/short_lived_test.go
  - services/mcp/todo_tools_test.go
  - services/scheduler/files_test.go
  - services/scheduler/followup_test.go
  - services/scheduler/scheduler_test.go
  - services/scheduler/unattended_test.go
-->

---
### Requirement: Prefixed ids supersede bare #N in other specs

Where another capability's scenario shows one of these ids as `#N`, the displayed form SHALL be the prefixed form defined here.

#### Scenario: Reply card heading

- **WHEN** `mytodo_add` returns the confirmation card for todo 7
- **THEN** the card's first line names `T-7` instead of `#7`

<!-- @trace
source: entity-id-prefix
updated: 2026-12-10
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/command/advice.go
  - contract-tests/harness/heartbeat.go
  - contract-tests/harness/inbox.go
  - contract-tests/harness/schedule.go
  - docs/design/frontend.md
  - domain/command/command.go
  - domain/entityref/entityref.go
  - domain/followup/followup.go
  - domain/heartbeat/preset.go
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_discussion_errors.go
  - domain/inbox/advice_format.go
  - domain/inbox/habit_analysis.go
  - domain/memory/details.go
  - domain/memory/memory.go
  - domain/project/project.go
  - domain/schedule/lifecycle.go
  - domain/schedule/schedule.go
  - scripts/test-views.cjs
  - services/conversation/commands.go
  - services/inbox/advice.go
  - services/inbox/advice_close.go
  - services/inbox/advice_reeval.go
  - services/inbox/autoask.go
  - services/inbox/telegram.go
  - services/mcp/advice_tools.go
  - services/mcp/card.go
  - services/mcp/coworker.go
  - services/mcp/entity_ids.go
  - services/mcp/followup_tools.go
  - services/mcp/general_tools.go
  - services/mcp/memory_tools.go
  - services/mcp/schedule_tools.go
  - services/mcp/server.go
  - services/mcp/todo_tools.go
  - services/scheduler/agent.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
  - views/index.html
  - views/js/shared/entity-ref.js
  - views/mini/index.html
tests:
  - contract-tests/batch9_helpers_test.go
  - contract-tests/entity_id_prefix_test.go
  - contract-tests/followup_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/inbox_advice_test.go
  - contract-tests/inbox_advice_todo_test.go
  - contract-tests/mcp_todos_test.go
  - contract-tests/memory_test.go
  - contract-tests/project_tools_test.go
  - contract-tests/schedule_data_test.go
  - contract-tests/schedule_exec_test.go
  - controllers/project/controller_test.go
  - database/repository/advice_multi_todo_test.go
  - database/repository/inbox_advice_accept_test.go
  - domain/command/command_test.go
  - domain/entityref/entityref_test.go
  - domain/followup/followup_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_format_test.go
  - domain/inbox/advice_related_test.go
  - domain/inbox/habit_analysis_test.go
  - domain/memory/memory_test.go
  - domain/project/project_test.go
  - domain/schedule/schedule_test.go
  - services/brain/advice_concurrency_test.go
  - services/brain/advice_test.go
  - services/brain/reload_test.go
  - services/brain/switch_agent_test.go
  - services/conversation/commands_test.go
  - services/heartbeat/presets_test.go
  - services/inbox/advice_buttons_test.go
  - services/inbox/advice_close_test.go
  - services/inbox/advice_test.go
  - services/inbox/autoask_test.go
  - services/inbox/telegram_test.go
  - services/mcp/advice_tools_test.go
  - services/mcp/card_test.go
  - services/mcp/entity_ids_test.go
  - services/mcp/followup_tools_test.go
  - services/mcp/general_tools_test.go
  - services/mcp/memory_notice_test.go
  - services/mcp/memory_tools_test.go
  - services/mcp/schedule_guard_test.go
  - services/mcp/schedule_tools_test.go
  - services/mcp/server_test.go
  - services/mcp/short_lived_test.go
  - services/mcp/todo_tools_test.go
  - services/scheduler/files_test.go
  - services/scheduler/followup_test.go
  - services/scheduler/scheduler_test.go
  - services/scheduler/unattended_test.go
-->