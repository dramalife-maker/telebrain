# habit-learning Specification

## Purpose

Learn the owner's habits from their decisions on inbox Advice, confirmed by the owner one by one, and apply them to later Advice.

## Requirements

### Requirement: Owner decisions on Advice are recorded

While the system runs, each of these owner actions on an Advice SHALL be recorded in the same transaction as the action, with the Advice id, the action and the time: dismiss, restore, change of kind (with the old and new kind), add to todos (with the todo reference), save a memory (with the memory id), a manual send that was sent (with the draft it started from and the sent text, each cut to 500 characters), and an answer to a question (with the question and answer, each cut to 300 characters). Automatic sends, closes by re-evaluation and closes by a linked todo SHALL NOT be recorded. Records older than 30 days SHALL be deleted by the existing cleanup.

#### Scenario: Dismiss is recorded

- **WHEN** the owner dismisses Advice 20
- **THEN** a `dismiss` record for Advice 20 with the current time exists

#### Scenario: Automatic actions are not recorded

- **WHEN** an automatic question is sent for Advice 20 and a re-evaluation resolves it
- **THEN** no decision record is written for Advice 20


<!-- @trace
source: habit-learning
updated: 2026-12-08
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/memory/query/memory.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796580000_create_habit_learning.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/memory/controller.go
  - controllers/memory/dto/dto.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_memo.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/inbox_decision.go
  - database/repository/inbox_habit.go
  - database/repository/memory.go
  - database/repository/update_preferences.go
  - domain/inbox/advice_related.go
  - domain/inbox/habit.go
  - domain/inbox/habit_analysis.go
  - domain/memory/details.go
  - domain/memory/memory.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/advice_reeval.go
  - services/inbox/autoask.go
  - services/inbox/habits.go
  - services/inbox/service.go
  - services/inbox/telegram.go
  - services/mcp/memory_tools.go
  - views/css/pages.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/settings/form.js
tests:
  - application/memory/unit_test/query/query_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/habit_tables_test.go
  - controllers/memory/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_decision_test.go
  - database/repository/memory_habit_test.go
  - domain/inbox/habit_analysis_test.go
  - domain/settings/registry_test.go
  - services/inbox/advice_test.go
  - services/inbox/autoask_test.go
  - services/inbox/habit_prompts_test.go
  - services/inbox/habits_test.go
  - services/mcp/memory_habit_tools_test.go
-->

---
### Requirement: Daily habit proposals

When `features.habit_learning` is true (default false), once per Taiwan day after 21:00 the system SHALL mark the day as run, expire the pending proposals of earlier days, and, when that day has decision records, run an isolated analysis turn without tools that reads the day's records (at most 50, newest kept, as untrusted data), the adopted habits numbered, and the proposals rejected in the last 30 days, and returns at most 5 proposals, each with a text of 1 to 60 characters, a reason, an optional source chat that appears in the day's records, and an optional number of an adopted habit it replaces. Extra proposals SHALL be dropped, longer texts cut with a warning, an unknown chat treated as no chat, and an invalid replace number treated as a new habit; an unreadable result SHALL be logged and not retried. When at least one proposal remains, the system SHALL send one message to the home thread listing each proposal with its scope and reason, with buttons `✅ 採用 N` and `✖ 不要 N` per proposal. A day without records SHALL send nothing.

#### Scenario: Proposals are sent at 21:00

- **GIVEN** the feature is on and today has 6 decision records
- **WHEN** the inbox step runs at 21:01 Taiwan time and the analyzer returns 3 proposals
- **THEN** one home-thread message lists the 3 proposals with their scopes and reasons and 6 buttons
- **AND** a later step the same day does not run the analysis again

#### Scenario: Quiet day sends nothing

- **GIVEN** the feature is on and today has no decision records
- **WHEN** the step runs after 21:00
- **THEN** no analysis runs and no message is sent

#### Scenario: Unanswered proposals expire the next day

- **GIVEN** proposal 7 from yesterday is still pending
- **WHEN** today's run starts
- **THEN** proposal 7 becomes expired and its buttons no longer act


<!-- @trace
source: habit-learning
updated: 2026-12-08
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/memory/query/memory.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796580000_create_habit_learning.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/memory/controller.go
  - controllers/memory/dto/dto.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_memo.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/inbox_decision.go
  - database/repository/inbox_habit.go
  - database/repository/memory.go
  - database/repository/update_preferences.go
  - domain/inbox/advice_related.go
  - domain/inbox/habit.go
  - domain/inbox/habit_analysis.go
  - domain/memory/details.go
  - domain/memory/memory.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/advice_reeval.go
  - services/inbox/autoask.go
  - services/inbox/habits.go
  - services/inbox/service.go
  - services/inbox/telegram.go
  - services/mcp/memory_tools.go
  - views/css/pages.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/settings/form.js
tests:
  - application/memory/unit_test/query/query_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/habit_tables_test.go
  - controllers/memory/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_decision_test.go
  - database/repository/memory_habit_test.go
  - domain/inbox/habit_analysis_test.go
  - domain/settings/registry_test.go
  - services/inbox/advice_test.go
  - services/inbox/autoask_test.go
  - services/inbox/habit_prompts_test.go
  - services/inbox/habits_test.go
  - services/mcp/memory_habit_tools_test.go
-->

---
### Requirement: Owner confirms each habit

Only the owner (`chat.admin_id`) SHALL be able to press the habit buttons, and only on the message of that proposal; a proposal that is no longer pending SHALL answer that it was handled and change nothing. Adopting SHALL store a memory tagged `習慣` whose title is the text, whose content is the text with the reason, and whose habit scope is the proposal's chat; a proposal that replaces habit N SHALL update that memory instead, or add a new one when it was deleted. When the memory limit is reached, adopting SHALL answer that memories are full and keep the proposal pending. Rejecting SHALL mark the proposal rejected. After each press the message SHALL be rewritten to show each decided proposal as adopted, rejected (not proposed again for 30 days) or replacing habit N, and the decided proposals' buttons SHALL be removed. Only global memories count as habits. The memory tools available to agent sessions SHALL refuse to create a memory tagged `習慣`, to change a memory's tag to or from `習慣`, or to edit or remove a memory tagged `習慣`; saving a memory from an Advice (記下來) SHALL refuse the tag `習慣` and SHALL refuse to replace a memory tagged `習慣`, answering that habits are only adopted from the daily proposals; only the habit buttons and the console memory page SHALL change habits.

#### Scenario: Adopting stores a habit

- **WHEN** the owner presses `✅ 採用 1` for the proposal `打卡、早安、收到這類訊息不用建卡` with no scope
- **THEN** a memory tagged `習慣` with that title and no habit scope exists
- **AND** the message shows `✅ 已採用：打卡、早安、收到這類訊息不用建卡` and the buttons of proposal 1 are gone

#### Scenario: Replacing updates the habit

- **GIVEN** adopted habit 2 is memory 40
- **WHEN** the owner adopts a proposal that replaces habit 2 with scope chat -100
- **THEN** memory 40 has the new title and habit scope -100

#### Scenario: Agent tools cannot write habits

- **WHEN** an agent session calls the memory add or update tool with tag `習慣`, or updates a memory tagged `習慣`
- **THEN** the tool refuses with an error and no memory changes
- **AND** the console memory page can still edit or delete that habit
- **AND** saving an Advice memo with tag `習慣`, or replacing a habit from an Advice memo, is refused
#### Scenario: Someone else cannot press

- **WHEN** a user other than the owner presses `✅ 採用 1`
- **THEN** nothing changes


<!-- @trace
source: habit-learning
updated: 2026-12-08
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/memory/query/memory.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796580000_create_habit_learning.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/memory/controller.go
  - controllers/memory/dto/dto.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_memo.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/inbox_decision.go
  - database/repository/inbox_habit.go
  - database/repository/memory.go
  - database/repository/update_preferences.go
  - domain/inbox/advice_related.go
  - domain/inbox/habit.go
  - domain/inbox/habit_analysis.go
  - domain/memory/details.go
  - domain/memory/memory.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/advice_reeval.go
  - services/inbox/autoask.go
  - services/inbox/habits.go
  - services/inbox/service.go
  - services/inbox/telegram.go
  - services/mcp/memory_tools.go
  - views/css/pages.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/settings/form.js
tests:
  - application/memory/unit_test/query/query_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/habit_tables_test.go
  - controllers/memory/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_decision_test.go
  - database/repository/memory_habit_test.go
  - domain/inbox/habit_analysis_test.go
  - domain/settings/registry_test.go
  - services/inbox/advice_test.go
  - services/inbox/autoask_test.go
  - services/inbox/habit_prompts_test.go
  - services/inbox/habits_test.go
  - services/mcp/memory_habit_tools_test.go
-->

---
### Requirement: Adopted habits guide Advice

While the feature is on, the initial analysis, re-evaluation and automatic question prompts SHALL include an owner habits block with the unexpired memories tagged `習慣` that apply to the Advice's source chat (no scope, or that chat), newest first, at most 20 and 2000 characters, sanitised, stating that they are the owner's confirmed preferences to follow unless they would break a rule of the prompt. Without applicable habits, or with the feature off, the block SHALL be absent. The memory page SHALL show the scope of a habit as `適用：全部` or `適用：<chat title>`.

#### Scenario: Scoped habit applies only to its chat

- **GIVEN** habit A with no scope and habit B scoped to chat -100
- **WHEN** a batch from chat -100 and a batch from chat -200 are analyzed
- **THEN** the prompt for -100 has A and B, and the prompt for -200 has only A

#### Scenario: Feature off adds no habits

- **GIVEN** the feature is off and habits exist
- **WHEN** a batch is analyzed
- **THEN** the prompt has no owner habits block

<!-- @trace
source: habit-learning
updated: 2026-12-08
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/memory/query/memory.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - cmd/rdbms/migrate/files/1796580000_create_habit_learning.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/memory/controller.go
  - controllers/memory/dto/dto.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - database/repository/inbox_advice.go
  - database/repository/inbox_advice_memo.go
  - database/repository/inbox_advice_outbound.go
  - database/repository/inbox_decision.go
  - database/repository/inbox_habit.go
  - database/repository/memory.go
  - database/repository/update_preferences.go
  - domain/inbox/advice_related.go
  - domain/inbox/habit.go
  - domain/inbox/habit_analysis.go
  - domain/memory/details.go
  - domain/memory/memory.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/advice_reeval.go
  - services/inbox/autoask.go
  - services/inbox/habits.go
  - services/inbox/service.go
  - services/inbox/telegram.go
  - services/mcp/memory_tools.go
  - views/css/pages.css
  - views/index.html
  - views/js/data/memory.js
  - views/js/settings/form.js
tests:
  - application/memory/unit_test/query/query_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/habit_tables_test.go
  - controllers/memory/controller_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/inbox_decision_test.go
  - database/repository/memory_habit_test.go
  - domain/inbox/habit_analysis_test.go
  - domain/settings/registry_test.go
  - services/inbox/advice_test.go
  - services/inbox/autoask_test.go
  - services/inbox/habit_prompts_test.go
  - services/inbox/habits_test.go
  - services/mcp/memory_habit_tools_test.go
-->