# assistant-display-name Specification

## Purpose

Let the operator name the assistant shown in the console and in the messages telebrain sends, with `助理` as the default.

## Requirements

### Requirement: Assistant display name setting

The setting `brain.display_name` SHALL hold the name of the assistant shown to the operator. It SHALL be stored in `app_settings`, returned and accepted by `GET`/`PUT /settings/api/config`, trimmed of surrounding whitespace, and limited to 20 characters; a longer value SHALL be refused with a field error. When it is missing or blank the name SHALL be `助理`. A `PUT` that omits it SHALL keep the stored value. The settings page SHALL edit it in the section titled `助理` with the label `顯示名稱`.

#### Scenario: Default name

- **GIVEN** a database without `brain.display_name`
- **WHEN** the console loads the settings
- **THEN** the display name is `助理`

#### Scenario: Too long

- **WHEN** the operator saves a display name of 21 characters
- **THEN** the save is refused with a field error on the display name


<!-- @trace
source: assistant-display-name
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/brain/query/hello.go
  - application/scheduledraft/scheduledraft.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/settings/query/get_assistant_name.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/scheduledraft/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/todotype/controller.go
  - docs/design/frontend.md
  - domain/scheduledraft/scheduledraft.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/conversation/commands.go
  - services/conversation/service.go
  - views/index.html
  - views/js/core/assistant-name.js
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/inbox/detail.js
  - views/js/inbox/thread.js
  - views/js/schedule/automation.js
  - views/js/schedule/create.js
  - views/js/settings/actions.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/todo-sync.js
  - views/js/settings/todo-types.js
  - views/js/shell/checklist.js
  - views/js/shell/status.js
tests:
  - application/brain/unit_test/query/hello_test.go
  - application/scheduledraft/unit_test/display_name_test.go
  - application/scheduledraft/unit_test/draft_test.go
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/batch2_helpers_test.go
  - contract-tests/command_reply_race_test.go
  - contract-tests/commands_test.go
  - contract-tests/summary_test.go
  - controllers/scheduledraft/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/display_name_test.go
  - controllers/setup/save_inbox_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/todotype/controller_leak_test.go
  - controllers/todotype/controller_test.go
  - controllers/todotype/display_name_test.go
  - domain/scheduledraft/scheduledraft_test.go
  - domain/settings/display_name_test.go
  - domain/settings/registry_test.go
  - services/brain/advice_test.go
  - services/brain/brain_test.go
  - services/brain/display_name_test.go
  - services/brain/reload_test.go
  - services/conversation/commands_project_manage_test.go
  - services/conversation/commands_test.go
  - services/conversation/display_name_test.go
  - services/supervisor/hello_test.go
  - services/supervisor/supervisor_test.go
-->

---
### Requirement: Operator-facing text uses the display name

Every text that the console shows or that telebrain itself sends to Telegram and that refers to the assistant SHALL use the display name where it used `大腦`, including the header label, the startup greeting, status and error messages. Text that does not contain `大腦`, such as the thinking placeholder, SHALL stay unchanged. Where another requirement specifies operator-facing text containing `大腦`, the system SHALL show the display name in its place. The title of the settings navigation section SHALL stay `助理` regardless of the display name. Text sent to an agent, such as prompts, briefings and MCP tool descriptions, SHALL NOT change and SHALL NOT include the display name. The console SHALL show a new display name after it is saved without reloading the page.

#### Scenario: Custom name in the header

- **GIVEN** the display name is `小美`
- **WHEN** the operator opens the console
- **THEN** the header shows `小美` with the agent and model where it showed `大腦`

#### Scenario: Startup greeting

- **GIVEN** the display name is `小美`
- **WHEN** telebrain starts and greets in Telegram
- **THEN** the greeting says `小美` where it said `大腦`

#### Scenario: Settings section keeps its title

- **GIVEN** the display name is `小美`
- **WHEN** the operator opens the settings page
- **THEN** the navigation section is titled `助理`

#### Scenario: Agents do not learn the name

- **GIVEN** the display name is `小美`
- **WHEN** a new brain session is opened
- **THEN** no prompt sent to the agent contains `小美`

<!-- @trace
source: assistant-display-name
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/brain/query/hello.go
  - application/scheduledraft/scheduledraft.go
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/settings/query/get_assistant_name.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/scheduledraft/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/todotype/controller.go
  - docs/design/frontend.md
  - domain/scheduledraft/scheduledraft.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - scripts/test-views.cjs
  - services/brain/advice.go
  - services/brain/brain.go
  - services/conversation/commands.go
  - services/conversation/service.go
  - views/index.html
  - views/js/core/assistant-name.js
  - views/js/data/memory.js
  - views/js/data/nav.js
  - views/js/inbox/detail.js
  - views/js/inbox/thread.js
  - views/js/schedule/automation.js
  - views/js/schedule/create.js
  - views/js/settings/actions.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/todo-sync.js
  - views/js/settings/todo-types.js
  - views/js/shell/checklist.js
  - views/js/shell/status.js
tests:
  - application/brain/unit_test/query/hello_test.go
  - application/scheduledraft/unit_test/display_name_test.go
  - application/scheduledraft/unit_test/draft_test.go
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/batch2_helpers_test.go
  - contract-tests/command_reply_race_test.go
  - contract-tests/commands_test.go
  - contract-tests/summary_test.go
  - controllers/scheduledraft/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/display_name_test.go
  - controllers/setup/save_inbox_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/todotype/controller_leak_test.go
  - controllers/todotype/controller_test.go
  - controllers/todotype/display_name_test.go
  - domain/scheduledraft/scheduledraft_test.go
  - domain/settings/display_name_test.go
  - domain/settings/registry_test.go
  - services/brain/advice_test.go
  - services/brain/brain_test.go
  - services/brain/display_name_test.go
  - services/brain/reload_test.go
  - services/conversation/commands_project_manage_test.go
  - services/conversation/commands_test.go
  - services/conversation/display_name_test.go
  - services/supervisor/hello_test.go
  - services/supervisor/supervisor_test.go
-->