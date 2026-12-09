# coworker-bot Specification

## Purpose

Let listed coworkers ask the telebrain bot questions in a coworker group, answered only from memories the owner allowed for that group, with unanswerable questions forwarded to the owner.

## Requirements

### Requirement: Coworker groups are configured and gated

`features.coworker_bot` SHALL default to false. Each `chat.allowed` entry SHALL have a kind, `trusted` (default) or `coworker`, and coworker entries SHALL have `memory_tags` (up to 10 tags of 1 to 30 characters, never `習慣`), at least one user id, and always require a mention; the home group SHALL NOT be a coworker group. While the feature is off, messages in coworker groups SHALL be ignored. While it is on, a coworker-group message SHALL be handled only when it mentions the bot and comes from a listed user, and at most 20 messages per group in a rolling 60 minutes SHALL reach the agent; beyond that the bot SHALL reply `我先休息一下，稍後再問`.

#### Scenario: Feature off ignores the group

- **GIVEN** group -300 is a coworker group and the feature is off
- **WHEN** a listed coworker mentions the bot there
- **THEN** no agent turn runs and nothing is sent

#### Scenario: Rate limit

- **GIVEN** the feature is on and group -300 already had 20 answered mentions in the last 60 minutes
- **WHEN** a 21st mention arrives
- **THEN** the bot replies `我先休息一下，稍後再問` without an agent turn

#### Scenario: Habit tag cannot be allowed

- **WHEN** the owner saves group -300 as coworker with memory tags `["B 專案","習慣"]`
- **THEN** the save is refused naming `習慣`


<!-- @trace
source: coworker-bot
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/followup/command/followup.go
  - application/schedule/command/schedule.go
  - application/schedule/settings.go
  - application/scheduledraft/scheduledraft.go
  - application/session/command/delete_session.go
  - application/session/unit_test/fake/fake.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796600000_create_coworker_bot.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/settings.go
  - database/repository/coworker.go
  - database/repository/session.go
  - database/repository/settings.go
  - domain/agent/agent.go
  - domain/coworker/question.go
  - domain/schedule/schedule.go
  - domain/session/session.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/profile.go
  - services/conversation/coworker.go
  - services/conversation/service.go
  - services/coworker/gate.go
  - services/coworker/limiter.go
  - services/coworker/owner.go
  - services/coworker/service.go
  - services/mcp/coworker.go
  - services/mcp/general_tools.go
  - services/mcp/message_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
  - services/telegram/allowlist.go
  - services/telegram/dispatcher.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
tests:
  - application/schedule/unit_test/command/coworker_target_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/coworker_tables_test.go
  - contract-tests/coworker_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/coworker_test.go
  - database/repository/session_delete_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
  - services/agent/acp/analysis_session_test.go
  - services/conversation/coworker_test.go
  - services/coworker/service_test.go
  - services/mcp/coworker_target_test.go
  - services/mcp/coworker_test.go
  - services/scheduler/coworker_test.go
  - services/scheduler/scheduler_test.go
  - services/telegram/allowlist_test.go
  - services/telegram/dispatcher_test.go
-->

---
### Requirement: Coworker sessions are confined

A coworker-group session SHALL never be treated as the main conversation, SHALL NOT receive the owner's briefing, memory list, continuation summary or memory notices, and SHALL receive only the coworker introduction. Each message SHALL be prefixed with the asker's name. It SHALL run only on claude-code with all native tools disabled, and its MCP tools SHALL be only `memory_list`, `memory_get`, `memory_search`, `datetime_now`, `datetime_convert`, `datetime_add` and `ask_owner`. The memory tools SHALL return only unexpired global memories whose tag is in the group's `memory_tags`, never memories tagged `習慣` or scoped to another chat. Its replies SHALL go only to its own group. When the session's agent is not claude-code, a coworker message SHALL be answered with `目前的 AI 設定不支援同事群組`. A coworker session SHALL use a dedicated mode with no resident MCP token, no built-in tools and a gate that allows only those seven tools; without a coworker token no session SHALL open. Coworker sessions SHALL NOT resume, SHALL NOT receive the access note or followup notices, SHALL ignore chat ids passed by the agent, and SHALL be closed and forgotten when the chat's kind changes. Messages with files or photos SHALL be answered `同事群組目前不支援附件` without downloading. Replies SHALL be plain text, and errors SHALL be answered `暫時無法回答，請稍後再問`.

#### Scenario: Only allowed memories are visible

- **GIVEN** group -300 allows `B 專案`, and global memories tagged `B 專案`, `A 專案` and `習慣` exist
- **WHEN** the coworker session calls `memory_list` and `memory_get` on the `A 專案` memory
- **THEN** the list holds only the `B 專案` memory and the get answers not found

#### Scenario: Kind change forgets the session

- **GIVEN** group -300 is trusted and has a live session
- **WHEN** the owner saves it as a coworker group
- **THEN** that session is closed and its record removed, and the next mention opens a fresh coworker session

#### Scenario: No owner context in a coworker session

- **WHEN** a new coworker session opens in group -300 without topics
- **THEN** it receives the coworker introduction only, not the briefing, memory list or summary, and its tool list has no todo, schedule, inbox, send_message or memory write tool


<!-- @trace
source: coworker-bot
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/followup/command/followup.go
  - application/schedule/command/schedule.go
  - application/schedule/settings.go
  - application/scheduledraft/scheduledraft.go
  - application/session/command/delete_session.go
  - application/session/unit_test/fake/fake.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796600000_create_coworker_bot.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/settings.go
  - database/repository/coworker.go
  - database/repository/session.go
  - database/repository/settings.go
  - domain/agent/agent.go
  - domain/coworker/question.go
  - domain/schedule/schedule.go
  - domain/session/session.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/profile.go
  - services/conversation/coworker.go
  - services/conversation/service.go
  - services/coworker/gate.go
  - services/coworker/limiter.go
  - services/coworker/owner.go
  - services/coworker/service.go
  - services/mcp/coworker.go
  - services/mcp/general_tools.go
  - services/mcp/message_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
  - services/telegram/allowlist.go
  - services/telegram/dispatcher.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
tests:
  - application/schedule/unit_test/command/coworker_target_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/coworker_tables_test.go
  - contract-tests/coworker_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/coworker_test.go
  - database/repository/session_delete_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
  - services/agent/acp/analysis_session_test.go
  - services/conversation/coworker_test.go
  - services/coworker/service_test.go
  - services/mcp/coworker_target_test.go
  - services/mcp/coworker_test.go
  - services/scheduler/coworker_test.go
  - services/scheduler/scheduler_test.go
  - services/telegram/allowlist_test.go
  - services/telegram/dispatcher_test.go
-->

---
### Requirement: Unanswerable questions go to the owner

`ask_owner` SHALL record the question (1 to 500 characters) and post to the home thread `❓ <group name> <asker> 問：` with the question and buttons `↩ 回覆` and `🙈 不用回`, which only the owner can press on that notice; the tool SHALL answer that it was forwarded, and a group SHALL have at most 10 pending forwarded questions. When the owner replies to that notice with text, if the group is still a coworker group and the feature is on, the bot SHALL post `<salutation> 回覆：<reply>` in the group as a reply to the original question, mark it answered, and answer in the home thread `✅ 已貼回 <group name>。` with a `📝 記下來（<first allowed tag>）` button that saves a global memory with that tag, titled with the question's first 60 characters and holding only the owner's answer. A reply after the group stopped being a coworker group SHALL be answered `這個群組已不是同事群組，沒有貼出` and SHALL NOT be posted; a non-text reply SHALL be refused. A second reply to an answered question SHALL get `這題已經回覆過`; `🙈 不用回` SHALL mark it dismissed without posting to the group.

#### Scenario: Owner answer is posted back

- **GIVEN** Paul asked in group -300 and the session called `ask_owner` with `mock 的 300 次要改成 30 次嗎？`
- **WHEN** the owner replies `改成 30 次，以產線為準。` to the home notice
- **THEN** the bot posts `Power 回覆：改成 30 次，以產線為準。` in group -300 replying to Paul's message
- **AND** the home thread gets `✅ 已貼回 B 專案群。` with a `📝 記下來（B 專案）` button

#### Scenario: Someone else cannot answer

- **WHEN** a user other than the owner presses `🙈 不用回` on the notice
- **THEN** nothing changes


<!-- @trace
source: coworker-bot
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/followup/command/followup.go
  - application/schedule/command/schedule.go
  - application/schedule/settings.go
  - application/scheduledraft/scheduledraft.go
  - application/session/command/delete_session.go
  - application/session/unit_test/fake/fake.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796600000_create_coworker_bot.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/settings.go
  - database/repository/coworker.go
  - database/repository/session.go
  - database/repository/settings.go
  - domain/agent/agent.go
  - domain/coworker/question.go
  - domain/schedule/schedule.go
  - domain/session/session.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/profile.go
  - services/conversation/coworker.go
  - services/conversation/service.go
  - services/coworker/gate.go
  - services/coworker/limiter.go
  - services/coworker/owner.go
  - services/coworker/service.go
  - services/mcp/coworker.go
  - services/mcp/general_tools.go
  - services/mcp/message_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
  - services/telegram/allowlist.go
  - services/telegram/dispatcher.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
tests:
  - application/schedule/unit_test/command/coworker_target_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/coworker_tables_test.go
  - contract-tests/coworker_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/coworker_test.go
  - database/repository/session_delete_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
  - services/agent/acp/analysis_session_test.go
  - services/conversation/coworker_test.go
  - services/coworker/service_test.go
  - services/mcp/coworker_target_test.go
  - services/mcp/coworker_test.go
  - services/scheduler/coworker_test.go
  - services/scheduler/scheduler_test.go
  - services/telegram/allowlist_test.go
  - services/telegram/dispatcher_test.go
-->

---
### Requirement: Owner-side automation cannot target coworker groups

Schedules, followups, heartbeat delivery and the `send_message` and `send_file` tools of non-coworker sessions SHALL refuse a coworker group as their destination: creating or editing such a schedule or followup SHALL fail with `同事群組不能當排程或通知的目標`, a stored one whose chat became a coworker group SHALL be skipped when it runs (logged, not sent), and the tools SHALL answer the same error without sending. Telebrain's own coworker replies and forwarded answers SHALL be the only messages sent to a coworker group.

#### Scenario: Schedule to a coworker group is refused

- **GIVEN** group -300 is a coworker group
- **WHEN** a schedule targeting chat -300 is created from the console or by `schedule_add`
- **THEN** creation fails with `同事群組不能當排程或通知的目標`

#### Scenario: Existing schedule is skipped after the kind change

- **GIVEN** a schedule targeting group -300 created while it was trusted
- **WHEN** group -300 becomes a coworker group and the schedule runs
- **THEN** nothing is sent to group -300 and the run is logged as skipped

<!-- @trace
source: coworker-bot
updated: 2026-12-09
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/followup/command/followup.go
  - application/schedule/command/schedule.go
  - application/schedule/settings.go
  - application/scheduledraft/scheduledraft.go
  - application/session/command/delete_session.go
  - application/session/unit_test/fake/fake.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796600000_create_coworker_bot.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/models/settings.go
  - database/repository/coworker.go
  - database/repository/session.go
  - database/repository/settings.go
  - domain/agent/agent.go
  - domain/coworker/question.go
  - domain/schedule/schedule.go
  - domain/session/session.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/profile.go
  - services/conversation/coworker.go
  - services/conversation/service.go
  - services/coworker/gate.go
  - services/coworker/limiter.go
  - services/coworker/owner.go
  - services/coworker/service.go
  - services/mcp/coworker.go
  - services/mcp/general_tools.go
  - services/mcp/message_tools.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/scheduler/followup.go
  - services/scheduler/scheduler.go
  - services/telegram/allowlist.go
  - services/telegram/dispatcher.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/create.js
  - views/js/schedule/detail.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
tests:
  - application/schedule/unit_test/command/coworker_target_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/coworker_tables_test.go
  - contract-tests/coworker_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/coworker_test.go
  - database/repository/session_delete_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
  - services/agent/acp/analysis_session_test.go
  - services/conversation/coworker_test.go
  - services/coworker/service_test.go
  - services/mcp/coworker_target_test.go
  - services/mcp/coworker_test.go
  - services/scheduler/coworker_test.go
  - services/scheduler/scheduler_test.go
  - services/telegram/allowlist_test.go
  - services/telegram/dispatcher_test.go
-->