# setup-wizard Specification

## Purpose

Defines the first-run setup wizard of the telebrain console: choosing an AI Provider, bot token, chat detection, start, inbox, and the next-steps checklist.

## Requirements

### Requirement: AI Provider tab edits launch settings

Each AI Provider tab SHALL let the operator edit the provider's command, args and environment variables, showing that empty command and args mean the defaults and listing environment variables by name with masked values. Saving SHALL go through the existing save and apply flow. The Agent editor's AI Provider field SHALL choose one provider by display name. The setup wizard SHALL save the brain agent referencing the default provider of the chosen kind.

#### Scenario: Add a config folder variable

- **WHEN** the operator adds `CLAUDE_CONFIG_DIR=D:\claude-work` on the Claude Code tab and saves and applies
- **THEN** the provider stores the variable and the tab shows it by name with a masked value

#### Scenario: Agent picks a provider

- **GIVEN** providers `Claude Code` and `Claude Code (2)`
- **WHEN** the operator edits an agent
- **THEN** the AI Provider field lists both by name and saving stores the chosen provider id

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
### Requirement: Brain profile detection API

The system SHALL expose `GET /settings/api/setup/agents` under the same same-origin check as the settings API, in both setup mode and running mode. The response SHALL list the profiles `claude-code`, `cursor`, `agy`, `kiro` and `codex`, each with its default command, whether that command is found on PATH, and whether the profile supports untrusted inbox content (false for `kiro` and `codex`). Detection SHALL NOT start the command.

#### Scenario: Installed and missing profiles

- **GIVEN** `claude-agent-acp` is on PATH and `kiro-cli` is not
- **WHEN** the console requests `GET /settings/api/setup/agents`
- **THEN** `claude-code` is reported installed with inbox support true
- **AND** `kiro` is reported not installed with inbox support false


<!-- @trace
source: setup-wizard-brain-step
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/query/get_brain_handshake.go
  - application/settings/query/list_brain_profiles.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
  - controllers/setup/controller.go
  - docs/design/frontend.md
  - domain/settings/brain_probe.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/acp/handshake.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/proc/tail.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/setup.js
tests:
  - contract-tests/setup_brain_test.go
  - controllers/setup/controller_test.go
  - services/agent/acp/fake_agent_test.go
  - services/agent/acp/handshake_test.go
  - services/agent/codex/handshake_test.go
  - services/agent/prober_test.go
-->

---
### Requirement: Brain handshake API

The system SHALL expose `POST /settings/api/setup/agents/check` accepting a `profile`, in both setup mode and running mode. It SHALL start the profile's default command, complete the protocol initialization (ACP `initialize` for ACP profiles; a version query for `codex`), stop the process, and return success or a failure reason. It SHALL NOT open a session, send a prompt or consume model quota. It SHALL time out after 20 seconds and stop the process. An unknown profile SHALL be rejected with HTTP 400.

#### Scenario: Handshake succeeds

- **GIVEN** the `claude-code` command is installed
- **WHEN** the console checks `claude-code`
- **THEN** the response reports success and no prompt was sent

#### Scenario: Command missing

- **WHEN** the console checks a profile whose command is not on PATH
- **THEN** the response reports failure with a reason naming the missing command

#### Scenario: Handshake times out

- **GIVEN** the command does not answer initialization
- **WHEN** 20 seconds pass
- **THEN** the response reports a timeout and the process is stopped


<!-- @trace
source: setup-wizard-brain-step
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/query/get_brain_handshake.go
  - application/settings/query/list_brain_profiles.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
  - controllers/setup/controller.go
  - docs/design/frontend.md
  - domain/settings/brain_probe.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/acp/handshake.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/proc/tail.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/setup.js
tests:
  - contract-tests/setup_brain_test.go
  - controllers/setup/controller_test.go
  - services/agent/acp/fake_agent_test.go
  - services/agent/acp/handshake_test.go
  - services/agent/codex/handshake_test.go
  - services/agent/prober_test.go
-->

---
### Requirement: Brain selection step

The first-run setup SHALL begin with a brain selection step that lists the five profiles with their installed state. A profile that is not installed SHALL expand into installation instructions of three to five steps with copyable commands and a link to the official documentation, and SHALL offer a re-check control. Selecting an installed profile SHALL run the handshake automatically and show its result; a failed handshake SHALL show the reason and SHALL NOT block the next step. Profiles without inbox support SHALL show that the inbox's proactive advice, classification and discussion are unavailable with them. The step SHALL NOT ask for a model or effort; saving SHALL store the selected profile as the brain agent with no model and no effort. The step SHALL NOT install anything.

#### Scenario: Missing brain shows instructions

- **GIVEN** `cursor` is not installed
- **WHEN** the operator selects `cursor`
- **THEN** installation steps with copyable commands and an official link are shown, with a re-check control

#### Scenario: Failed handshake does not block

- **GIVEN** the selected profile is installed but its handshake fails
- **WHEN** the result is shown
- **THEN** the failure reason is visible and the operator can continue to the bot token step

#### Scenario: Limited profile is labelled

- **WHEN** the step lists `codex`
- **THEN** it states that inbox proactive advice, classification and discussion are unavailable with it

<!-- @trace
source: setup-wizard-brain-step
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/query/get_brain_handshake.go
  - application/settings/query/list_brain_profiles.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
  - controllers/setup/controller.go
  - docs/design/frontend.md
  - domain/settings/brain_probe.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/acp/handshake.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/proc/tail.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/setup.js
tests:
  - contract-tests/setup_brain_test.go
  - controllers/setup/controller_test.go
  - services/agent/acp/fake_agent_test.go
  - services/agent/acp/handshake_test.go
  - services/agent/codex/handshake_test.go
  - services/agent/prober_test.go
-->

---
### Requirement: Inbox wizard step

After save and start, the setup wizard SHALL show a skippable inbox step before the completion view. The step SHALL show instructions of three to five steps for obtaining an API ID and API hash at my.telegram.org with a link to the official page, and fields for both values. It SHALL then log in the user account through the existing user-client login API: phone number, login code, and the two-step verification password when Telegram asks for it. After a successful login it SHALL list the recent dialogs, private chats and groups separately, and let the operator pick chats to listen to; each picked chat SHALL be added to the matching whitelist with the dialog title as its display label. The step SHALL end with a proactive advice switch that is on by default with a one-line explanation; when the selected brain does not support untrusted inbox content, the switch SHALL be hidden and proactive advice SHALL stay off. Saving the step SHALL change only the inbox whitelists and the proactive advice setting. Skipping SHALL change nothing.

#### Scenario: Login then pick chats

- **GIVEN** the operator entered a valid API ID, API hash, phone number and login code
- **WHEN** the login succeeds
- **THEN** recent dialogs are listed in private and group sections, and the picked chats are saved to the matching whitelists with their titles as labels

#### Scenario: Two-step verification

- **GIVEN** the account has a two-step verification password
- **WHEN** the login code is accepted
- **THEN** the step asks for the password before listing dialogs

#### Scenario: Advice switch for a supported brain

- **GIVEN** the selected brain is `claude-code`
- **WHEN** the step reaches its last screen
- **THEN** the proactive advice switch is shown and on, and saving stores proactive advice enabled

#### Scenario: Advice switch hidden for codex

- **GIVEN** the selected brain is `codex`
- **WHEN** the step reaches its last screen
- **THEN** no proactive advice switch is shown and proactive advice stays off

#### Scenario: Skip changes nothing

- **WHEN** the operator skips the inbox step
- **THEN** the stored settings are unchanged and the completion view opens


<!-- @trace
source: setup-wizard-inbox-step
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/settings/command/save_inbox_watch.go
  - application/userclient/command/login.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/setup/controller.go
  - controllers/setup/save_inbox.go
  - docs/design/frontend.md
  - domain/userclient/state.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/userclient/service.go
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/settings/actions.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/setup.js
  - views/js/shell/nav.js
tests:
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/setup_inbox_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/save_inbox_test.go
  - controllers/setup/use_free_port_test.go
  - services/supervisor/supervisor_test.go
  - services/userclient/service_test.go
-->

---
### Requirement: Inbox step reachable from settings

The settings page's inbox section SHALL offer a control that opens the inbox wizard step. When the user account is already logged in, the step SHALL start at the chat picking screen with the current whitelists checked.

#### Scenario: Reopen after skipping

- **GIVEN** the operator skipped the inbox step during setup
- **WHEN** the operator opens it from the settings page
- **THEN** it starts at the API ID instructions and completing it saves the whitelists

<!-- @trace
source: setup-wizard-inbox-step
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/settings/command/save_inbox_watch.go
  - application/userclient/command/login.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/setup/controller.go
  - controllers/setup/save_inbox.go
  - docs/design/frontend.md
  - domain/userclient/state.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/userclient/service.go
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/settings/actions.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/setup.js
  - views/js/shell/nav.js
tests:
  - application/settings/unit_test/command/save_inbox_watch_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/setup_inbox_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/save_inbox_test.go
  - controllers/setup/use_free_port_test.go
  - services/supervisor/supervisor_test.go
  - services/userclient/service_test.go
-->

---
### Requirement: Setup wizard steps and resume

When `GET /settings/api/config` returns `source` `template`, the console SHALL open the setup wizard, showing one step at a time with a step bar above it, in order: AI Provider selection (the brain selection step), bot token, chat detection, save and start, inbox (skippable), completion. The step bar SHALL list only the steps that are available; until the inbox step exists, save and start SHALL lead directly to the completion view. Leaving the AI Provider step with a provider that is not installed SHALL ask for confirmation, stating that the brain cannot answer after start until it is installed; confirming SHALL continue and cancelling SHALL stay on the step. The bot token step SHALL check the token format as it is typed. The chat detection step SHALL use `POST /settings/api/setup/detect` and SHALL offer manual entry of the admin id and home group id; choosing a private chat SHALL fill the admin id and leave the home group id empty, and choosing a group SHALL fill both. Save and start SHALL submit a full configuration with template defaults for unspecified fields and an `allowed` map with exactly one entry keyed by the home group id (the admin id when the home group id is empty) whose `user_ids` contain the admin id with `require_mention` false, then apply it without a confirmation dialog; before storing anything, setup mode SHALL verify the bot token and home chat of the configuration to be saved (getMe and the startup preflight) and, when that fails, SHALL store nothing, stay in setup mode, and the wizard SHALL show the reason on the save and start step, also after a reload; after a successful apply the wizard SHALL follow a changed port to its new URL and stay on the save and start step showing progress until the status API reports that startup has completed (every component started and the greeting sent), a field separate from `mode`. When the service cannot be reached after the apply, the step SHALL tell the operator to check the tray message or the log. The wizard SHALL remember completed steps and non-secret fields in the browser in storage that survives a change of setup-mode port (for example a cookie on the loopback host, since setup mode uses a random port) and resume at the first unfinished step; the bot token SHALL NOT be stored in the browser and SHALL be asked again on resume. The wizard SHALL NOT offer a control to leave it for the advanced settings; the full settings page becomes available after the first start. While the wizard is open on a template configuration, the top navigation tabs SHALL be disabled with a note that they become available after setup, and no navigation or `view` URL parameter SHALL take the operator out of the wizard.

#### Scenario: Steps in order

- **WHEN** the wizard opens on a template configuration
- **THEN** it shows only the AI Provider step, and the step bar lists AI Provider, bot token, chat detection and save and start

#### Scenario: Continue with a provider that is not installed

- **GIVEN** the selected AI Provider is not installed
- **WHEN** the operator presses next on the AI Provider step
- **THEN** a confirmation states that the brain cannot answer until installed, and only confirming moves to the bot token step

#### Scenario: Resume after closing

- **GIVEN** the operator selected a provider and detected a group, then closed the page before saving
- **WHEN** the wizard opens again
- **THEN** the provider and chat are kept, the bot token field is empty, and the wizard shows the bot token step

#### Scenario: Private chat as home

- **WHEN** the operator saves with admin id `111` and no home group id
- **THEN** the saved `allowed` map has one entry keyed `111` with `user_ids` `[111]`


<!-- @trace
source: setup-wizard-skeleton
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/command/save_config.go
  - application/settings/command/start_setup.go
  - application/settings/command/use_free_port.go
  - application/settings/query/list_setup_chats.go
  - cmd/server/autostart_other.go
  - cmd/server/autostart_windows.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - controllers/onboarding/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/setup/detect.go
  - controllers/setup/use_free_port.go
  - controllers/status/controller.go
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/event/event.go
  - domain/onboarding/onboarding.go
  - domain/runtime/runtime.go
  - domain/settings/ports.go
  - domain/settings/setup_detect.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/conversation/service.go
  - services/desktop/console.go
  - services/desktop/window.go
  - services/events/sources.go
  - services/onboarding/turn_log.go
  - services/supervisor/gate.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
  - services/telegram/detect.go
  - views/css/pages.css
  - views/css/shell.css
  - views/index.html
  - views/js/app.js
  - views/js/core/events.js
  - views/js/core/state.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/models.js
  - views/js/settings/port-conflict.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/state.js
  - views/js/shell/checklist.js
  - views/js/shell/nav.js
  - views/js/shell/status.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/fakes_test.go
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/start_setup_test.go
  - application/settings/unit_test/query/list_setup_chats_test.go
  - cmd/server/open_on_start_windows_test.go
  - contract-tests/setup_detect_test.go
  - contract-tests/setup_wizard_test.go
  - controllers/onboarding/controller_test.go
  - controllers/settings/controller_leak_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/status/controller_test.go
  - domain/settings/ports_test.go
  - domain/settings/setup_detect_test.go
  - services/brain/turn_record_test.go
  - services/desktop/console_test.go
  - services/events/sources_test.go
  - services/onboarding/turn_log_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/port_conflict_test.go
  - services/supervisor/startup_test.go
  - services/supervisor/state_internal_test.go
  - services/supervisor/state_test.go
  - services/supervisor/supervisor_test.go
  - services/supervisor/sync_test.go
  - services/telegram/detect_test.go
-->

---
### Requirement: Free MCP port on first start

When save and start is submitted from the wizard and the configured MCP port cannot be bound on the configured host, the system SHALL choose the first port from 8765 to 8865 that can be bound, store it as the MCP port, and start with it; the completion view SHALL show the console URL with the actual port. When no port in that range is free, the save SHALL be rejected with a message saying so. When the system starts in setup mode because the MCP port is in use, the setup page SHALL name the occupied port and SHALL offer one action that stores the first free port in the same range and applies it.

#### Scenario: Default port is taken

- **GIVEN** port 8765 is in use by another program
- **WHEN** the operator presses save and start
- **THEN** the configuration is stored with port 8766 and the completion view shows `http://127.0.0.1:8766`

#### Scenario: Port conflict in setup mode

- **GIVEN** the stored port is in use at startup
- **WHEN** the setup page opens
- **THEN** it names the occupied port and offers to switch to a free port


<!-- @trace
source: setup-wizard-skeleton
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/command/save_config.go
  - application/settings/command/start_setup.go
  - application/settings/command/use_free_port.go
  - application/settings/query/list_setup_chats.go
  - cmd/server/autostart_other.go
  - cmd/server/autostart_windows.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - controllers/onboarding/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/setup/detect.go
  - controllers/setup/use_free_port.go
  - controllers/status/controller.go
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/event/event.go
  - domain/onboarding/onboarding.go
  - domain/runtime/runtime.go
  - domain/settings/ports.go
  - domain/settings/setup_detect.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/conversation/service.go
  - services/desktop/console.go
  - services/desktop/window.go
  - services/events/sources.go
  - services/onboarding/turn_log.go
  - services/supervisor/gate.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
  - services/telegram/detect.go
  - views/css/pages.css
  - views/css/shell.css
  - views/index.html
  - views/js/app.js
  - views/js/core/events.js
  - views/js/core/state.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/models.js
  - views/js/settings/port-conflict.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/state.js
  - views/js/shell/checklist.js
  - views/js/shell/nav.js
  - views/js/shell/status.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/fakes_test.go
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/start_setup_test.go
  - application/settings/unit_test/query/list_setup_chats_test.go
  - cmd/server/open_on_start_windows_test.go
  - contract-tests/setup_detect_test.go
  - contract-tests/setup_wizard_test.go
  - controllers/onboarding/controller_test.go
  - controllers/settings/controller_leak_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/status/controller_test.go
  - domain/settings/ports_test.go
  - domain/settings/setup_detect_test.go
  - services/brain/turn_record_test.go
  - services/desktop/console_test.go
  - services/events/sources_test.go
  - services/onboarding/turn_log_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/port_conflict_test.go
  - services/supervisor/startup_test.go
  - services/supervisor/state_internal_test.go
  - services/supervisor/state_test.go
  - services/supervisor/supervisor_test.go
  - services/supervisor/sync_test.go
  - services/telegram/detect_test.go
-->

---
### Requirement: Completion view and next steps checklist

After save and start (and the inbox step when it is shown), the wizard SHALL show a completion view with a next-steps checklist. The required item SHALL ask the operator to send a message to the bot in Telegram and SHALL be checked once the brain has delivered at least one reply; when the most recent brain turn failed, the item SHALL show the failure reason and the login instructions of the selected AI Provider. The optional items SHALL be connecting the inbox, registering a project and enabling auto-start on login. Connecting the inbox and registering a project SHALL each offer a control that opens the matching settings; enabling auto-start SHALL show instructions to tick the login auto-start item in the tray icon's menu. Each optional item SHALL be checked from the server state (user client connected with at least one whitelisted chat, at least one registered project, the auto-start value present). The same checklist SHALL appear on the Overview until every item is checked or the operator dismisses it; the dismissal SHALL be remembered in the browser.

#### Scenario: First reply checks the item

- **GIVEN** the completion view is open
- **WHEN** the brain delivers its first reply in Telegram
- **THEN** the required item becomes checked without reloading

#### Scenario: Brain not logged in

- **GIVEN** the most recent brain turn failed because the agent is not logged in
- **WHEN** the checklist is shown
- **THEN** the required item shows the reason and the selected provider's login instructions

#### Scenario: Auto-start from the tray

- **WHEN** the checklist shows the auto-start item
- **THEN** it explains how to enable auto-start from the tray icon's menu, and the item becomes checked once the auto-start value exists

#### Scenario: Dismissed checklist

- **WHEN** the operator dismisses the checklist on the Overview
- **THEN** it no longer appears there after reloading


<!-- @trace
source: setup-wizard-skeleton
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/command/save_config.go
  - application/settings/command/start_setup.go
  - application/settings/command/use_free_port.go
  - application/settings/query/list_setup_chats.go
  - cmd/server/autostart_other.go
  - cmd/server/autostart_windows.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - controllers/onboarding/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/setup/detect.go
  - controllers/setup/use_free_port.go
  - controllers/status/controller.go
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/event/event.go
  - domain/onboarding/onboarding.go
  - domain/runtime/runtime.go
  - domain/settings/ports.go
  - domain/settings/setup_detect.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/conversation/service.go
  - services/desktop/console.go
  - services/desktop/window.go
  - services/events/sources.go
  - services/onboarding/turn_log.go
  - services/supervisor/gate.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
  - services/telegram/detect.go
  - views/css/pages.css
  - views/css/shell.css
  - views/index.html
  - views/js/app.js
  - views/js/core/events.js
  - views/js/core/state.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/models.js
  - views/js/settings/port-conflict.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/state.js
  - views/js/shell/checklist.js
  - views/js/shell/nav.js
  - views/js/shell/status.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/fakes_test.go
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/start_setup_test.go
  - application/settings/unit_test/query/list_setup_chats_test.go
  - cmd/server/open_on_start_windows_test.go
  - contract-tests/setup_detect_test.go
  - contract-tests/setup_wizard_test.go
  - controllers/onboarding/controller_test.go
  - controllers/settings/controller_leak_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/status/controller_test.go
  - domain/settings/ports_test.go
  - domain/settings/setup_detect_test.go
  - services/brain/turn_record_test.go
  - services/desktop/console_test.go
  - services/events/sources_test.go
  - services/onboarding/turn_log_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/port_conflict_test.go
  - services/supervisor/startup_test.go
  - services/supervisor/state_internal_test.go
  - services/supervisor/state_test.go
  - services/supervisor/supervisor_test.go
  - services/supervisor/sync_test.go
  - services/telegram/detect_test.go
-->

---
### Requirement: AI Provider settings section

The settings page SHALL present the installed AI tools as an "AI Provider" section with one tab per provider (`claude-code`, `cursor`, `agy`, `kiro`, `codex`). Each tab SHALL show the provider's installed state from `GET /settings/api/setup/agents`, a re-check control that runs the handshake, its installation instructions only while it is not installed, its login instructions (collapsed when it is installed), its limitations (no untrusted inbox content for `kiro` and `codex`), its model catalog with the behavior of "Model catalog view in Models section", and a control that creates an agent using this provider. The section SHALL be reachable directly from the settings navigation and SHALL replace the separate Models section; stored data and APIs SHALL be unchanged.

#### Scenario: Provider tab shows status and models

- **WHEN** the operator opens the AI Provider section and the `cursor` tab
- **THEN** the tab shows whether cursor is installed, a re-check control, its instructions and its cached models

#### Scenario: Installed provider hides installation steps

- **GIVEN** `claude-code` is installed
- **WHEN** the operator opens its tab
- **THEN** no installation steps are shown and the login instructions are available collapsed


<!-- @trace
source: setup-wizard-skeleton
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/command/save_config.go
  - application/settings/command/start_setup.go
  - application/settings/command/use_free_port.go
  - application/settings/query/list_setup_chats.go
  - cmd/server/autostart_other.go
  - cmd/server/autostart_windows.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - controllers/onboarding/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/setup/detect.go
  - controllers/setup/use_free_port.go
  - controllers/status/controller.go
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/event/event.go
  - domain/onboarding/onboarding.go
  - domain/runtime/runtime.go
  - domain/settings/ports.go
  - domain/settings/setup_detect.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/conversation/service.go
  - services/desktop/console.go
  - services/desktop/window.go
  - services/events/sources.go
  - services/onboarding/turn_log.go
  - services/supervisor/gate.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
  - services/telegram/detect.go
  - views/css/pages.css
  - views/css/shell.css
  - views/index.html
  - views/js/app.js
  - views/js/core/events.js
  - views/js/core/state.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/models.js
  - views/js/settings/port-conflict.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/state.js
  - views/js/shell/checklist.js
  - views/js/shell/nav.js
  - views/js/shell/status.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/fakes_test.go
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/start_setup_test.go
  - application/settings/unit_test/query/list_setup_chats_test.go
  - cmd/server/open_on_start_windows_test.go
  - contract-tests/setup_detect_test.go
  - contract-tests/setup_wizard_test.go
  - controllers/onboarding/controller_test.go
  - controllers/settings/controller_leak_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/status/controller_test.go
  - domain/settings/ports_test.go
  - domain/settings/setup_detect_test.go
  - services/brain/turn_record_test.go
  - services/desktop/console_test.go
  - services/events/sources_test.go
  - services/onboarding/turn_log_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/port_conflict_test.go
  - services/supervisor/startup_test.go
  - services/supervisor/state_internal_test.go
  - services/supervisor/state_test.go
  - services/supervisor/supervisor_test.go
  - services/supervisor/sync_test.go
  - services/telegram/detect_test.go
-->

---
### Requirement: Create an agent from an AI Provider

The create-agent control of an AI Provider tab SHALL open the Agent section with a new, unsaved agent whose provider is that tab's provider and whose name is prefilled with the provider id, or the provider id followed by `-2`, `-3` and so on when that name is taken; the operator MAY edit the name and choose a model, and the agent SHALL be saved through the existing save and apply flow. The control SHALL also be available for a provider that is not installed, with a note that the agent cannot run until the provider is installed. The Agent editor SHALL label the profile field "AI Provider".

#### Scenario: Add a Claude Code agent while the brain uses Codex

- **GIVEN** the brain agent uses `codex` and `claude-code` is now installed
- **WHEN** the operator opens the `claude-code` tab and activates the create-agent control
- **THEN** the Agent section shows a new unsaved agent with provider `claude-code` named `claude-code` (or `claude-code-2` when taken), and the brain agent is unchanged


<!-- @trace
source: setup-wizard-skeleton
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/command/save_config.go
  - application/settings/command/start_setup.go
  - application/settings/command/use_free_port.go
  - application/settings/query/list_setup_chats.go
  - cmd/server/autostart_other.go
  - cmd/server/autostart_windows.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - controllers/onboarding/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/setup/detect.go
  - controllers/setup/use_free_port.go
  - controllers/status/controller.go
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/event/event.go
  - domain/onboarding/onboarding.go
  - domain/runtime/runtime.go
  - domain/settings/ports.go
  - domain/settings/setup_detect.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/conversation/service.go
  - services/desktop/console.go
  - services/desktop/window.go
  - services/events/sources.go
  - services/onboarding/turn_log.go
  - services/supervisor/gate.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
  - services/telegram/detect.go
  - views/css/pages.css
  - views/css/shell.css
  - views/index.html
  - views/js/app.js
  - views/js/core/events.js
  - views/js/core/state.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/models.js
  - views/js/settings/port-conflict.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/state.js
  - views/js/shell/checklist.js
  - views/js/shell/nav.js
  - views/js/shell/status.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/fakes_test.go
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/start_setup_test.go
  - application/settings/unit_test/query/list_setup_chats_test.go
  - cmd/server/open_on_start_windows_test.go
  - contract-tests/setup_detect_test.go
  - contract-tests/setup_wizard_test.go
  - controllers/onboarding/controller_test.go
  - controllers/settings/controller_leak_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/status/controller_test.go
  - domain/settings/ports_test.go
  - domain/settings/setup_detect_test.go
  - services/brain/turn_record_test.go
  - services/desktop/console_test.go
  - services/events/sources_test.go
  - services/onboarding/turn_log_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/port_conflict_test.go
  - services/supervisor/startup_test.go
  - services/supervisor/state_internal_test.go
  - services/supervisor/state_test.go
  - services/supervisor/supervisor_test.go
  - services/supervisor/sync_test.go
  - services/telegram/detect_test.go
-->

---
### Requirement: Brain section chooses an agent

The settings page's brain section SHALL choose the brain from a drop-down of the configured agents and SHALL NOT offer its own provider picker. When the stored brain agent is not among the configured agents, the drop-down SHALL still show it as the selected value, marked as not configured. It SHALL show a hint linking to the AI Provider section for checking installation and creating agents.

#### Scenario: Brain section links to providers

- **WHEN** the operator opens the brain section
- **THEN** the brain is chosen from the agent list and a link opens the AI Provider section


<!-- @trace
source: setup-wizard-skeleton
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/command/save_config.go
  - application/settings/command/start_setup.go
  - application/settings/command/use_free_port.go
  - application/settings/query/list_setup_chats.go
  - cmd/server/autostart_other.go
  - cmd/server/autostart_windows.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - controllers/onboarding/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/setup/detect.go
  - controllers/setup/use_free_port.go
  - controllers/status/controller.go
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/event/event.go
  - domain/onboarding/onboarding.go
  - domain/runtime/runtime.go
  - domain/settings/ports.go
  - domain/settings/setup_detect.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/conversation/service.go
  - services/desktop/console.go
  - services/desktop/window.go
  - services/events/sources.go
  - services/onboarding/turn_log.go
  - services/supervisor/gate.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
  - services/telegram/detect.go
  - views/css/pages.css
  - views/css/shell.css
  - views/index.html
  - views/js/app.js
  - views/js/core/events.js
  - views/js/core/state.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/models.js
  - views/js/settings/port-conflict.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/state.js
  - views/js/shell/checklist.js
  - views/js/shell/nav.js
  - views/js/shell/status.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/fakes_test.go
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/start_setup_test.go
  - application/settings/unit_test/query/list_setup_chats_test.go
  - cmd/server/open_on_start_windows_test.go
  - contract-tests/setup_detect_test.go
  - contract-tests/setup_wizard_test.go
  - controllers/onboarding/controller_test.go
  - controllers/settings/controller_leak_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/status/controller_test.go
  - domain/settings/ports_test.go
  - domain/settings/setup_detect_test.go
  - services/brain/turn_record_test.go
  - services/desktop/console_test.go
  - services/events/sources_test.go
  - services/onboarding/turn_log_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/port_conflict_test.go
  - services/supervisor/startup_test.go
  - services/supervisor/state_internal_test.go
  - services/supervisor/state_test.go
  - services/supervisor/supervisor_test.go
  - services/supervisor/sync_test.go
  - services/telegram/detect_test.go
-->

---
### Requirement: Runtime polling names its update types

Because Telegram keeps the `allowed_updates` of the last `getUpdates` call, and chat detection calls it with `["message"]`, the running bot's long polling SHALL always pass `allowed_updates` containing `message` and `callback_query`.

#### Scenario: Buttons work after detection

- **GIVEN** chat detection ran with `allowed_updates` `["message"]`
- **WHEN** the runtime starts polling
- **THEN** its `getUpdates` requests carry `message` and `callback_query`, and inline button presses are received

<!-- @trace
source: setup-wizard-skeleton
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/command/save_config.go
  - application/settings/command/start_setup.go
  - application/settings/command/use_free_port.go
  - application/settings/query/list_setup_chats.go
  - cmd/server/autostart_other.go
  - cmd/server/autostart_windows.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/tray_windows.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - controllers/onboarding/controller.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - controllers/setup/controller.go
  - controllers/setup/detect.go
  - controllers/setup/use_free_port.go
  - controllers/status/controller.go
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/event/event.go
  - domain/onboarding/onboarding.go
  - domain/runtime/runtime.go
  - domain/settings/ports.go
  - domain/settings/setup_detect.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/brain.go
  - services/conversation/service.go
  - services/desktop/console.go
  - services/desktop/window.go
  - services/events/sources.go
  - services/onboarding/turn_log.go
  - services/supervisor/gate.go
  - services/supervisor/state.go
  - services/supervisor/supervisor.go
  - services/telegram/client.go
  - services/telegram/detect.go
  - views/css/pages.css
  - views/css/shell.css
  - views/index.html
  - views/js/app.js
  - views/js/core/events.js
  - views/js/core/state.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-guides.js
  - views/js/settings/brain-setup.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/models.js
  - views/js/settings/port-conflict.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/setup.js
  - views/js/settings/state.js
  - views/js/shell/checklist.js
  - views/js/shell/nav.js
  - views/js/shell/status.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/fakes_test.go
  - application/settings/unit_test/command/first_start_port_test.go
  - application/settings/unit_test/command/start_setup_test.go
  - application/settings/unit_test/query/list_setup_chats_test.go
  - cmd/server/open_on_start_windows_test.go
  - contract-tests/setup_detect_test.go
  - contract-tests/setup_wizard_test.go
  - controllers/onboarding/controller_test.go
  - controllers/settings/controller_leak_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - controllers/setup/detect_test.go
  - controllers/setup/use_free_port_test.go
  - controllers/status/controller_test.go
  - domain/settings/ports_test.go
  - domain/settings/setup_detect_test.go
  - services/brain/turn_record_test.go
  - services/desktop/console_test.go
  - services/events/sources_test.go
  - services/onboarding/turn_log_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/port_conflict_test.go
  - services/supervisor/startup_test.go
  - services/supervisor/state_internal_test.go
  - services/supervisor/state_test.go
  - services/supervisor/supervisor_test.go
  - services/supervisor/sync_test.go
  - services/telegram/detect_test.go
-->