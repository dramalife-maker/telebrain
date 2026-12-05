# settings-web-ui Specification

## Purpose

TBD - created by archiving change 'add-settings-web-ui'. Update Purpose after archive.

## Requirements

### Requirement: Built-in settings page

The system SHALL serve a single-page desktop UI from the built-in HTTP server, embedded in the binary without any frontend build step. When the full runtime is healthy, the UI and its APIs SHALL be mounted on the same axum instance as the MCP server. `GET /` and `GET /settings` SHALL return that page. The page SHALL consist of `index.html` plus stylesheets and scripts stored under `src/static/`; a debug build SHALL read them from disk and a release build SHALL embed them in the binary. Settings JSON APIs SHALL remain under `/settings/api/*`. All listeners for this UI SHALL bind to 127.0.0.1 only. Opening `/settings` SHALL show the Settings tool.

#### Scenario: Settings page available in normal mode

- **GIVEN** the application started normally with a valid config
- **WHEN** the user opens `/settings` on the configured MCP host and port in a browser
- **THEN** the settings tool loads and can call the settings API on the same origin

#### Scenario: App shell available at root

- **GIVEN** the application started normally with a valid config
- **WHEN** the user opens `/` on the configured MCP host and port
- **THEN** the same embedded page loads

#### Scenario: Settings listener never binds externally

- **WHEN** any settings listener starts (normal or setup mode)
- **THEN** it is bound to 127.0.0.1 regardless of the configured MCP host value


<!-- @trace
source: console-static-split
updated: 2026-11-07
code:
  - CLAUDE.md
  - src/static/js/planning/date.js
  - src/static/js/core/banner.js
  - build.rs
  - src/static/js/data/memory.js
  - src/static/js/schedule/drawer.js
  - src/settings/tests.rs
  - src/static/js/core/dom.js
  - src/settings/handlers.rs
  - src/static/css/shell.css
  - src/settings/mod.rs
  - src/static/js/settings/models.js
  - src/static/js/shell/status.js
  - docs/design/frontend.md
  - scripts/test-control-panel.cjs
  - src/static/js/core/state.js
  - src/static/css/pages.css
  - src/static/js/settings/form.js
  - src/static/index.html
  - docs/design/implementation-gap.md
  - src/settings/page.html
  - src/static/js/settings/inbox.js
  - src/static/js/settings/chat.js
  - src/static/js/shell/nav.js
  - src/static/js/data/projects.js
  - src/static/js/settings/agents.js
  - src/static/js/planning/overview.js
  - PRODUCT.md
  - Cargo.toml
  - src/static/js/data/sessions.js
  - docs/design/console.md
  - src/static/js/planning/todos.js
  - src/static/css/tokens.css
  - src/static/js/planning/calendar.js
  - src/static/js/settings/actions.js
  - src/static/js/data/nav.js
  - src/static/js/settings/state.js
  - src/static/js/app.js
  - src/static/js/schedule/list.js
  - src/static/js/shell/url.js
-->

---
### Requirement: Setup mode on invalid config or port conflict

When the config file is missing or invalid, or the configured MCP port is already in use, the system SHALL start a setup-mode listener on an OS-assigned ephemeral port serving the desktop UI (Status, Logs, and Settings tools) and their APIs, without starting the full runtime (no Telegram polling, brain, or scheduler). The actual setup URL SHALL be written to the log. When a normal startup fails after the MCP listener has been bound and the system falls back to setup mode, the system SHALL stop the MCP server and release that MCP port before the setup-mode listener starts.

#### Scenario: Port conflict enters setup mode

- **GIVEN** the configured MCP port is bound by another process
- **WHEN** the application starts
- **THEN** a setup-mode listener starts on an ephemeral 127.0.0.1 port, the URL is logged, and the full runtime does not start

#### Scenario: Invalid config enters setup mode

- **GIVEN** the config file fails to parse
- **WHEN** the application starts
- **THEN** the application enters setup mode
- **AND** the settings page shows an editable template form
- **AND** the page shows a notice that settings could not be read
- **AND** the page does not instruct the operator to edit a text file

#### Scenario: Missing config enters setup mode with an editable form

- **GIVEN** the config file does not exist
- **WHEN** the application starts
- **THEN** the application enters setup mode
- **AND** the settings page shows an editable template form
- **AND** Save is enabled

#### Scenario: Setup mode serves status and logs APIs

- **GIVEN** the application is in setup mode
- **WHEN** a same-origin client requests `GET /api/status` or `GET /api/logs`
- **THEN** the setup-mode listener responds 200 with JSON
- **AND** the full runtime does not start

#### Scenario: Normal startup unchanged

- **GIVEN** a valid config and a free MCP port
- **WHEN** the application starts
- **THEN** the full runtime starts and no setup-mode listener is created

#### Scenario: Startup failure after binding releases the MCP port

- **GIVEN** a valid config with MCP port `P` and the MCP listener on `P` has been bound
- **WHEN** a later startup step (MCP readiness probe, chat start, chat preflight, or brain start) fails and the system falls back to setup mode
- **THEN** `P` can be bound again before the setup-mode listener starts
- **AND** applying corrected settings from setup mode does not fail with a port-in-use error for `P`


<!-- @trace
source: release-mcp-port-on-start-failure
updated: 2026-11-16
code:
  - src/main.rs
-->

---
### Requirement: Config read and write with validation

The settings API SHALL return a renderable configuration on every successful `GET /settings/api/config`: persisted settings from SQLite with secret fields (Telegram bot token, MCP token) masked when settings rows can be loaded, or a first-run template when settings are missing or unreadable. The MCP token SHALL be masked with the same placeholder in every response — `store`, `template`, and the invalid-store fallback — regardless of whether an underlying value exists. The JSON SHALL include `ok` true, `source` (`store` or `template`), `notice` (null when `source` is `store`), and `config`. The `config` object SHALL NOT include a `database` field. Saving SHALL validate required fields, value ranges, and port availability, and SHALL write settings to SQLite only when validation passes. Writes SHALL update the changed keys of `app_settings` (never a state flag) and replace `chat_allowed` and `agents` in one transaction; `inbox.user_client_configured` in a request SHALL be ignored, because that flag is written by the login of the user account. The system SHALL NOT create a `config.yaml.bak` file. A secret field received with the mask placeholder SHALL retain its existing value when the original store value can be read. When no original store value can be read and the MCP token field still holds the mask placeholder, the system SHALL generate a new MCP token before validating and writing, so saving never fails for a missing MCP token.

#### Scenario: Secrets masked on read

- **WHEN** the settings page requests the current config from a readable store that has a Telegram token
- **THEN** `source` is `store`
- **AND** the Telegram token field contains the mask placeholder, not the plaintext token

#### Scenario: MCP token masked on every response

- **WHEN** the settings page requests the current config, whether `source` resolves to `store`, `template`, or the invalid-store fallback
- **THEN** the `mcp.token` field contains the mask placeholder
- **AND** the plaintext MCP token, and any freshly generated value, never appear in the response

#### Scenario: Missing settings returns template

- **GIVEN** the database has no settings rows
- **WHEN** the settings page requests the current config
- **THEN** `ok` is true
- **AND** `source` is `template`
- **AND** `config` is the first-run template
- **AND** Save remains enabled on the page

#### Scenario: Unreadable settings returns template

- **GIVEN** settings rows exist but cannot be assembled into a valid config
- **WHEN** the settings page requests the current config
- **THEN** `ok` is true
- **AND** `source` is `template`
- **AND** `notice` is non-empty

#### Scenario: Save with validation failure

- **WHEN** the user saves a config whose port is already in use
- **THEN** the API responds with per-field errors naming the unavailable port and the store settings are not modified

#### Scenario: Masked secret preserved on save

- **GIVEN** the store already contains a Telegram token
- **WHEN** the user saves changes to other fields while the token field still shows the mask placeholder
- **THEN** the written settings retain the original token value

#### Scenario: MCP token generated on first save

- **GIVEN** the database has no settings rows
- **WHEN** the user saves a config whose `mcp.token` field holds the mask placeholder
- **THEN** the system generates a new MCP token before validation runs
- **AND** the written settings contain that generated, non-empty MCP token
- **AND** the save does not fail with a validation error naming `mcp.token`

#### Scenario: MCP token preserved on save regardless of submitted value

- **GIVEN** the store already contains an MCP token
- **WHEN** the user saves changes to other fields
- **THEN** the written settings retain the original MCP token value
- **AND** this holds no matter what value the request's `mcp.token` field contains

#### Scenario: Save writes store without yaml backup

- **WHEN** a save passes validation
- **THEN** settings are written to SQLite in one transaction
- **AND** no `config.yaml.bak` file is created

#### Scenario: Config JSON omits database path

- **WHEN** `GET /settings/api/config` succeeds with either `store` or `template`
- **THEN** the `config` object has no `database` field


<!-- @trace
source: app-settings-kv
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/command/login.go
  - application/userclient/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1796132200_update_onboarding_dismissed.go
  - cmd/rdbms/migrate/files/1796173624_update_app_settings_key_value.go
  - cmd/rdbms/migrate/files/helper.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
  - database/models/settings.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/settings_rows.go
  - docs/design/architecture.md
  - docs/design/go-structure.md
  - domain/settings/registry.go
  - domain/settings/repository.go
tests:
  - application/userclient/unit_test/command/login_errors_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/rdbms/migrate/app_settings_kv_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - cmd/rdbms/migrate/onboarding_dismissed_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/app_settings_kv_test.go
  - contract-tests/batch9_helpers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/userclient/controller_test.go
  - database/repository/settings_keyvalue_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
-->

---
### Requirement: Port availability check endpoint

The settings API SHALL provide an endpoint that checks whether a given host and port can be bound, so the settings page can validate the port field as the user edits it.

#### Scenario: Check a free port

- **WHEN** the page queries the check endpoint with a free host and port
- **THEN** the API reports the port as available

#### Scenario: Check an occupied port

- **WHEN** the page queries the check endpoint with a port bound by another process
- **THEN** the API reports the port as unavailable


<!-- @trace
source: add-settings-web-ui
updated: 2026-08-12
code:
  - src/schedules.rs
  - src/agents/profile.rs
  - examples/mcp_smoke.rs
  - src/lib.rs
  - src/permissions.rs
  - src/agents/profiles/kiro.rs
  - src/commands.rs
  - src/mcp/relay.rs
  - src/tray/mod.rs
  - Cargo.toml
  - src/scheduler.rs
  - installer/telebrain.iss
  - src/agents/acp.rs
  - src/agents/profiles/codex.rs
  - assets/icon.ico
  - build.rs
  - src/main.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - scripts/package.ps1
  - src/settings/mod.rs
  - src/settings/state.rs
  - src/agents/base.rs
  - src/sessions.rs
  - README.md
  - src/db/userdata.rs
  - src/projects.rs
  - src/settings/tests.rs
  - src/tray/autostart.rs
  - src/cli.rs
  - assets/new.png
  - src/tray/mutex.rs
  - src/db/store.rs
  - src/settings/page.html
  - src/mcp/server.rs
  - src/chat/telegram.rs
  - src/config.rs
  - src/agents/profiles/mod.rs
-->

---
### Requirement: Apply and restart runtime in-process

The settings API SHALL provide an apply endpoint that reloads the saved config and rebuilds the full runtime inside the same process: the existing shutdown sequence runs first, then the app is rebuilt with the new config. If the rebuild fails, the process SHALL stay alive in setup mode and report the error summary to the settings page. Configuration edited externally while running SHALL NOT take effect for non-agent settings until the next apply. Changes to the SQLite `agents` table SHALL take effect on the next ACP session open or force-rebuild for the affected agent name without requiring apply-and-restart, as specified by `agent-config-at-session`.

When apply runs while the process is already serving the full runtime on the configured MCP listen address, the preflight that checks whether the saved MCP port can be bound SHALL treat that same listen address as held by this process: if the saved `mcp.port` equals the port this process is still serving for the apply HTTP response, preflight SHALL NOT fail solely because that port cannot be bound a second time. If the saved port differs, preflight SHALL still require the new port to be free for bind. Setup-mode apply (no formal MCP listener held by this process for that port) SHALL continue to require a successful bind probe of the saved port.

#### Scenario: Apply from setup mode

- **GIVEN** the application is in setup mode after a port conflict
- **WHEN** the user fixes the port, saves, and applies
- **THEN** the full runtime starts in the same process and the settings page moves to the configured MCP port

#### Scenario: Apply failure stays in setup mode

- **GIVEN** the application is in setup mode
- **WHEN** apply is requested but the runtime fails to start with the saved config
- **THEN** the process remains alive in setup mode and the settings page displays the failure summary

#### Scenario: External non-agent edits ignored until apply

- **GIVEN** the application is running normally
- **WHEN** non-agent configuration (for example MCP port or chat allowlist) is edited externally without an apply request
- **THEN** runtime behavior for those settings continues with the previously applied config

#### Scenario: External agents table edit applies on next session open

- **GIVEN** the application is running normally
- **WHEN** an `agents` table row is updated externally without an apply request
- **AND** the system later opens or force-rebuilds an ACP session for that agent name
- **THEN** that session uses the updated row without an apply-and-restart

#### Scenario: Apply while still listening on the same MCP port succeeds preflight bind check

- **GIVEN** the application is running normally and listening on MCP port `P`
- **AND** the saved config still uses MCP port `P`
- **WHEN** the operator requests apply-and-restart
- **THEN** preflight does not fail with a port-in-use error solely because this process still holds `P` for the apply response
- **AND** after a successful apply the runtime rebuilds in-process

#### Scenario: Apply to a different occupied MCP port still fails

- **GIVEN** the application is running normally and listening on MCP port `P`
- **AND** the saved config uses a different port `Q` that is bound by another process
- **WHEN** the operator requests apply-and-restart
- **THEN** preflight fails with a port-in-use error for `Q`


<!-- @trace
source: fix-apply-mcp-port-self-bind
updated: 2026-09-05
code:
  - src/telegram_user/mod.rs
  - src/main.rs
  - src/telegram_user/receive.rs
-->

---
### Requirement: Settings page left navigation

When the Settings tool is active, the UI SHALL present the inner navigation sections in the list column of the list-detail layout, grouped under `AI`, `Telegram`, `待辦` and `系統`, in this order: `AI 總覽`, `AI Provider`, `Agent`, `大腦`, `聊天`, `收件匣`, `待辦類型`, `連線與連接埠`, `排程器`, `日誌`. The Chat section SHALL contain Telegram bot token, admin id, home group id, optional home thread id, and the allowlist editor. The Inbox section SHALL contain the tabs defined by the inbox requirement. The Brain section SHALL contain the cards defined by the brain requirement. The Agent section SHALL contain the agent catalog editor and SHALL NOT contain the model catalog. The AI Provider section SHALL contain the model catalog. The `連線與連接埠` section SHALL contain MCP host, MCP port, MCP token, database path and permissions. The `排程器` section SHALL contain the scheduler fields. The `日誌` section SHALL show the daily log tail, refreshed every 3000 milliseconds only while that section is visible. Opening the Settings tool without a section SHALL show the Chat section, and `section=whitelist` SHALL open the Inbox section. Save SHALL remain global to the configuration and SHALL appear in the bottom bar defined by the save bar requirement while there are unapplied changes. The Settings tool SHALL NOT show the page action row.

#### Scenario: First load shows Chat section

- **WHEN** the Settings tool becomes active without a section
- **THEN** the Chat section is visible and the other sections are not the active view

#### Scenario: Switching sections does not save

- **GIVEN** the operator has edited a field in Chat without saving
- **WHEN** the operator selects the Brain section
- **THEN** the Brain section becomes visible and the unsaved Chat edit remains in the page until it is saved and applied, discarded, or the page is reloaded

#### Scenario: AI Provider section is distinct from Agent

- **WHEN** the Settings tool is active
- **THEN** the inner navigation includes an AI Provider item distinct from Agent
- **AND** selecting AI Provider shows the model catalog
- **AND** selecting Agent does not show the model catalog

#### Scenario: Logs polling follows the section

- **GIVEN** the Logs section is visible
- **WHEN** the operator selects the Chat section
- **THEN** the page stops requesting `GET /api/logs`

#### Scenario: Old whitelist link opens the inbox

- **WHEN** the operator opens `/settings?section=whitelist`
- **THEN** the Inbox section is visible

#### Scenario: Save bar follows unapplied changes

- **GIVEN** there are no unapplied changes
- **WHEN** the operator changes a field
- **THEN** the bottom bar appears with `放棄` and `儲存並套用`


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Operator-facing copy never mentions YAML

User-visible strings on the settings page and in `notice` from `GET /settings/api/config` SHALL NOT contain `yaml`, `YAML`, `config.yaml`, `config.example.yaml`, `文字編輯器`, or `__KEEP__`. A Telegram token that already has a stored value SHALL be presented as already set (masked), without exposing the mask placeholder as instructional copy. The settings page SHALL NOT display the database file path. The settings page SHALL NOT tell the operator to open or copy a text file.

#### Scenario: Missing-settings notice has no file-format words

- **GIVEN** the database has no settings rows
- **WHEN** the settings page loads
- **THEN** the notice tells the operator to fill in settings and save
- **AND** the notice does not mention YAML, a config filename, or a text editor

#### Scenario: Unreadable-settings notice has no file-format words

- **GIVEN** settings rows exist but cannot be assembled into a valid config
- **WHEN** the settings page loads
- **THEN** the notice tells the operator that settings could not be read and that saving will create new settings
- **AND** the notice does not mention YAML, a config filename, or a text editor


<!-- @trace
source: config-to-sqlite
updated: 2026-08-26
code:
  - src/settings/handlers.rs
  - src/db/settings.rs
  - src/db/schema.sql
  - src/tray/mod.rs
  - CHANGELOG.md
  - src/db/mod.rs
  - src/db/store.rs
  - src/main.rs
  - src/cli.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/settings/state.rs
  - src/config.rs
  - config.example.yaml
  - README.md
-->

---
### Requirement: Allowlist and agent rows can be added and removed

The Chat allowlist and the Agent catalog SHALL be edited as lists of rows. The operator SHALL be able to add a row and remove a row without typing map keys in a nested object. When the allowlist is empty, the Chat section SHALL still show one blank allowlist row. Collecting the form SHALL omit allowlist rows whose chat id and user ids are both empty.

#### Scenario: Add an allowlist row

- **GIVEN** the Chat section shows one allowlist row
- **WHEN** the operator adds a row and fills a new chat id and user ids
- **THEN** saving includes both allowlist entries

#### Scenario: Blank allowlist row omitted

- **GIVEN** one filled allowlist row and one completely empty allowlist row
- **WHEN** the operator saves
- **THEN** the written config contains only the filled allowlist entry


<!-- @trace
source: settings-ui-without-yaml
updated: 2026-08-13
code:
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/tray/window.rs
  - src/tray/mod.rs
  - src/main.rs
  - src/config.rs
-->

---
### Requirement: Existing config keeps full settings form

When `GET /settings/api/config` returns `source` `store`, the Settings tool SHALL show the existing four-section settings form and SHALL NOT open in the simple first-run form.

#### Scenario: Store source uses full form

- **GIVEN** readable settings rows in the database
- **WHEN** the Settings tool loads
- **THEN** the Chat, Brain, Agent, and System sections are available
- **AND** the simple-only three-field layout is not the default


<!-- @trace
source: config-to-sqlite
updated: 2026-08-26
code:
  - src/settings/handlers.rs
  - src/db/settings.rs
  - src/db/schema.sql
  - src/tray/mod.rs
  - CHANGELOG.md
  - src/db/mod.rs
  - src/db/store.rs
  - src/main.rs
  - src/cli.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/settings/state.rs
  - src/config.rs
  - config.example.yaml
  - README.md
-->

---
### Requirement: Agent catalog selects CLI profile instead of command and args

The Agent catalog editor SHALL present an AI Provider selector whose options are the configured providers, shown by display name and stored as the provider id. The editor SHALL NOT present command, args or environment fields; those belong to the provider. Each row SHALL still include name, model, effort, enabled, and good_at. Collecting the form SHALL persist the selected provider id.

#### Scenario: Agent row has a provider and no command fields

- **WHEN** the operator opens the Agent section
- **THEN** each agent row shows an AI Provider selector
- **AND** the row does not show command, args or environment inputs

#### Scenario: Two agents share a provider

- **GIVEN** rows named `cursor` and `crm-devops` both choosing the `Cursor` provider
- **WHEN** the operator saves
- **THEN** both agents store that provider's id and remain distinct catalog keys


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: Model fields use the cached profile list

The Brain model field and each Agent catalog row's model field SHALL present a selector populated from `GET /api/models` for the relevant profile (brain uses the selected brain agent's profile; an agent row uses that row's profile). The selector SHALL only include models where `enabled` is true. If the current saved value is not among the enabled options, the selector SHALL still show that value so saving does not drop it. The operator SHALL be able to save a model id that is not in the list. When the models API is unavailable, the fields SHALL fall back to a text input.

#### Scenario: Agent row model options follow profile

- **GIVEN** `/api/models?profile=cursor` returns ids `claude-haiku-4.5` and `auto`, both `enabled` true
- **WHEN** the operator sets an agent row profile to `cursor`
- **THEN** that row's model selector includes those ids and an empty default option

#### Scenario: Unknown saved model is kept

- **GIVEN** an agent row has model `my-custom-id` which is not in the cached list
- **WHEN** the Agent section renders that row
- **THEN** the model selector includes `my-custom-id`

#### Scenario: Disabled model excluded unless currently selected

- **GIVEN** `/api/models?profile=cursor` returns `claude-haiku-4.5` (`enabled` true) and `legacy-model` (`enabled` false)
- **WHEN** an agent row with profile `cursor` and no saved model renders
- **THEN** the selector includes `claude-haiku-4.5` and does not include `legacy-model`

#### Scenario: Disabled model kept when it is the saved value

- **GIVEN** `/api/models?profile=cursor` returns `legacy-model` with `enabled` false
- **AND** an agent row's saved model is `legacy-model`
- **WHEN** the Agent section renders that row
- **THEN** the selector includes `legacy-model` as a selectable option


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: Model catalog view in Models section

The Models section SHALL show one tab per known profile (`claude-code`, `cursor`, `codex`, `agy`); tab labels SHALL show the profile name only, without a model count. The `claude-code` tab SHALL load its cached list automatically (`GET /api/models?profile=claude-code`, no `refresh`) whenever the Models section becomes active. Every other profile SHALL load its cached list automatically (`GET /api/models?profile=<name>`, no `refresh`) the first time its tab is shown, and SHALL request `refresh=1` only when the operator activates its refresh control. While a refresh request is in flight, the refresh control SHALL be disabled and SHALL show a loading state. Each tab SHALL offer a search field, a show-all toggle and a summary of enabled and total models. By default the list SHALL show enabled models only; with show-all on or a non-empty search it SHALL show every matching model, marking disabled ones as disabled. Toggling a model's checkbox SHALL call `PUT /api/models/toggle` for that `(profile, model_id)`; on success the row SHALL briefly show `已生效`, and on failure the checkbox SHALL revert to its prior state and an error SHALL be shown. When a refresh request fails, the tab SHALL keep showing its previous list and SHALL display the error text.

#### Scenario: Opening Models section loads Claude Code list automatically

- **WHEN** the operator opens the Models section
- **THEN** the `claude-code` tab's model list is populated without the operator clicking anything

#### Scenario: CLI-backed profile shows its cached list

- **GIVEN** the `cursor` profile has stored models
- **WHEN** the operator opens the `cursor` tab
- **THEN** the tab shows the stored models without the operator clicking refresh
- **AND** no `refresh=1` request has been made for `cursor`

#### Scenario: Opening Agent section does not show the catalog

- **WHEN** the operator opens the Agent section
- **THEN** the model catalog is not visible in that section

#### Scenario: Refresh button shows loading state

- **WHEN** the operator activates the `cursor` refresh control
- **THEN** that control is disabled and shows a loading indication until the request completes

#### Scenario: Tab labels carry no count

- **GIVEN** the `claude-code` list has loaded with 13 enabled models
- **WHEN** the operator looks at the Models section tabs
- **THEN** the `claude-code` tab label shows only the profile name, and the enabled and total counts appear only in the tab's summary


<!-- @trace
source: models-tab-no-count
updated: 2026-12-02
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/settings/models.js
-->

---
### Requirement: Allowed-chat rows can be labeled in the settings UI

The settings page's allowed-chat list SHALL show an optional label text input alongside each chat id, bound to that row's `label`. Saving the settings form SHALL include each row's label in the submitted config. A blank label input SHALL be submitted as no label rather than an empty string.

#### Scenario: Operator adds a label to an allowed chat

- **WHEN** the operator types `工程群` into the label field of an allowed-chat row and saves
- **THEN** the saved config's `chat_allowed` entry for that chat id includes label `工程群`

#### Scenario: Blank label saves as no label

- **WHEN** the operator leaves a row's label field blank and saves
- **THEN** the saved config's `chat_allowed` entry for that chat id has no label


<!-- @trace
source: chat-allowed-label
updated: 2026-08-27
code:
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - config.example.yaml
  - src/db/schema.sql
  - src/db/settings.rs
  - src/settings/page.html
  - src/config.rs
-->

---
### Requirement: Desktop memory list shows the chat label when known

The desktop memory list SHALL display, for each thread-scoped memory row, the label of its `chat_id` when that chat id has a non-empty label in `chat_allowed`; otherwise it SHALL display the numeric chat id (and thread id) as before this change. Global memory rows SHALL be displayed exactly as before this change.

#### Scenario: Known chat id displays its label

- **GIVEN** a `chat_allowed` entry for chat id `-100` with label `工程群`
- **WHEN** the desktop memory list renders a memory row scoped to chat `-100`
- **THEN** the row displays `工程群` instead of `-100`

#### Scenario: Unknown chat id falls back to the numeric id

- **GIVEN** no `chat_allowed` entry exists for chat id `-200`
- **WHEN** the desktop memory list renders a memory row scoped to chat `-200`
- **THEN** the row displays `-200`

#### Scenario: Global memory display is unaffected

- **WHEN** the desktop memory list renders a global memory row
- **THEN** the row is displayed the same as before this change, without a chat label

<!-- @trace
source: chat-allowed-label
updated: 2026-08-27
code:
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - config.example.yaml
  - src/db/schema.sql
  - src/db/settings.rs
  - src/settings/page.html
  - src/config.rs
-->

---
### Requirement: Settings page has no permission-bypass control

The settings page SHALL NOT render any control for a permission-bypass default, and the config JSON exchanged with `/settings/api/config` SHALL NOT include a `permissions` field.

#### Scenario: Settings page has no bypass checkbox

- **WHEN** the operator opens `/settings`
- **THEN** the rendered page contains no checkbox or field labeled for permission bypass

#### Scenario: Config JSON omits permissions

- **WHEN** the settings page requests or saves the current config via `/settings/api/config`
- **THEN** the JSON body has no `permissions` key

<!-- @trace
source: remove-permission-bypass-toggle
updated: 2026-08-27
code:
  - src/brain.rs
  - src/agents/profiles/claude_code.rs
  - src/agents/profile.rs
  - src/settings/page.html
  - src/db/settings.rs
  - README.md
  - src/agents/profiles/cursor.rs
  - src/placeholder_status.rs
  - src/agents/acp.rs
  - src/scheduler.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/commands.rs
  - examples/acp_smoke.rs
  - config.example.yaml
  - src/agents/base.rs
  - src/agents/profiles/kiro.rs
  - src/agents/profiles/codex.rs
  - src/db/store.rs
  - src/permissions.rs
  - src/main.rs
  - src/db/schema.sql
-->

---
### Requirement: Settings UI can edit the brain briefing template

The Settings page Brain section SHALL include a control that opens a dialog with a multi-line editor for the brain briefing template. The editor SHALL load the current stored value (empty when the database value is NULL). Saving an empty value SHALL clear the stored template (persist NULL). The editor's help text SHALL state that an empty value uses the built-in default and that `{{agents}}` is the agent-list placeholder and `{{operator}}` is the operator-salutation placeholder. The page SHALL NOT claim that saving immediately rebriefs an already-open session.

#### Scenario: Brain section opens the briefing editor

- **WHEN** the operator opens the Brain section and chooses the briefing control
- **THEN** a dialog shows a multi-line field for the briefing template

#### Scenario: Empty briefing save clears stored template

- **WHEN** the operator saves an empty briefing field
- **THEN** the persisted `brain_briefing` value is NULL


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Settings UI can load the built-in brain briefing default into the editor

The Settings page Brain section SHALL provide a control that loads the built-in default brain briefing template into the multi-line briefing field. Activating that control SHALL set the field value to the built-in default text (including the `{{agents}}` placeholder) without persisting settings by itself. The page SHALL obtain that default text from the settings config API response (read-only defaults payload), not from a second hardcoded copy in page markup. If the defaults payload is missing, the control SHALL NOT clear a non-empty briefing field.

#### Scenario: Brain section shows load-default control

- **WHEN** the operator opens the Settings page
- **THEN** the Brain section contains a control to load the built-in briefing default

#### Scenario: Load default fills the editor without saving

- **WHEN** the operator activates the load-default control
- **AND** the config API has provided `defaults.brain_briefing`
- **THEN** the briefing multi-line field equals that default string
- **AND** the system does not persist settings solely because of that activation

<!-- @trace
source: settings-load-default-briefing
updated: 2026-09-04
code:
  - src/brain.rs
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
-->

---
### Requirement: Settings page exposes user-client login and status

The built-in settings page SHALL include controls to start and complete Telegram user-client login (API credentials, phone code, optional 2FA) and SHALL show whether the user client is connected or requires re-login. The page SHALL NOT display raw session secrets after login.

#### Scenario: Login section visible on settings page

- **WHEN** an operator opens `GET /settings`
- **THEN** the page includes a user-client login and connection-status section

#### Scenario: Connected status without session echo

- **WHEN** a valid user-client session exists
- **AND** the settings page loads connection status from the settings API
- **THEN** the UI shows connected
- **THEN** the API payload used by the page does not include the raw session secret


<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
### Requirement: Settings page manages inbox whitelist, digest times, and retention

The settings page SHALL let the operator view and edit the watched direct chats and groups through the inbox requirement, the digest clock times, and the retention day settings. The digest times and retention days SHALL be edited in the tab `摘要與保留` and saved with `儲存並套用`. The watched chats SHALL be picked in the tabs `私訊` and `群組` from the chats of the connected account and saved immediately through the inbox save API into SQLite-backed storage, prefilling the display label from the dialog title when available.

#### Scenario: Digest times editable in UI

- **WHEN** the operator changes digest times on the settings page and saves and applies
- **THEN** a subsequent settings load shows the new times

#### Scenario: Chat picker requires a connected account

- **WHEN** the user client is not connected
- **THEN** `私訊` and `群組` offer `前往帳號連線` instead of the chat list
- **WHEN** the user client is connected
- **THEN** the operator can tick chats in the list

#### Scenario: Ticked chat keeps its title as label

- **WHEN** the user client is connected
- **AND** the operator ticks a chat that has a title
- **THEN** the saved whitelist entry includes that title as the display label


<!-- @trace
source: inbox-watch-tabs
updated: 2026-12-03
code:
  - .impeccable/config.json
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
-->

---
### Requirement: Settings page prefills stored user-client API credentials

When SQLite-backed settings already contain user-client `api_id` and `api_hash`, a re-login SHALL use them without asking the operator to retype them and SHALL NOT display the hash; the `api_hash` SHALL stay masked or already-set when the credential fields are shown by `更換 API 金鑰`, which starts the fields empty. The page SHALL NOT display the raw session secret.

#### Scenario: Re-login skips stored credentials

- **WHEN** settings contain a stored user-client api_id and api_hash
- **AND** the operator chooses `重新登入`
- **THEN** the dialog asks only for the phone number and code

#### Scenario: Masked api_hash keeps prior value on login start

- **WHEN** settings contain a stored user-client api_hash
- **AND** the operator starts login without typing a new hash
- **THEN** the login flow uses the previously stored api_hash


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Brain section includes operator salutation field

The Settings page Brain section SHALL include a single-line control for the operator salutation bound to `brain.operator_salutation`. The control SHALL load the current stored value (empty when NULL). Help text SHALL state that an empty value means hello and briefing do not use a special address, and that briefing templates may use `{{operator}}`. Saving an empty value SHALL persist NULL. Saving SHALL NOT claim to rebrief an already-open session.

#### Scenario: Brain section shows salutation field

- **WHEN** the operator opens the Brain section
- **THEN** the Brain section contains a single-line field for operator salutation

#### Scenario: Empty salutation save clears stored value

- **WHEN** the operator saves an empty salutation field
- **THEN** the persisted `operator_salutation` value is NULL

<!-- @trace
source: operator-salutation
updated: 2026-09-05
code:
  - src/db/settings.rs
  - src/config.rs
  - src/db/schema.sql
  - src/brain.rs
  - src/settings/page.html
  - src/settings/tests.rs
  - src/main.rs
  - src/db/store.rs
-->

---
### Requirement: Settings page edits heartbeat settings

The Automation tool SHALL provide a `心跳` section with an enable toggle, an interval in minutes, and an optional active-hours field in `HH:MM-HH:MM` form. The section SHALL show the currently stored values on load and SHALL carry its own bar with `放棄` and `儲存並套用` that saves all settings. Invalid values SHALL be reported using the page's existing field-error display and SHALL NOT be saved.

#### Scenario: Stored values are shown

- **GIVEN** stored heartbeat settings are enabled, interval 15, active hours `08:00-23:00`
- **WHEN** the operator opens `心跳` in the Automation tool
- **THEN** the section shows enabled, 15, and `08:00-23:00`

#### Scenario: Enabling the heartbeat persists

- **WHEN** the user turns on the toggle and chooses `儲存並套用`
- **THEN** the stored `heartbeat_enabled` becomes true

#### Scenario: Malformed active hours are reported

- **WHEN** the user enters `25:00-26:00` as active hours and chooses `儲存並套用`
- **THEN** the page reports a field error and nothing is saved


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Static frontend assets

The system SHALL expose `GET /static/{*path}` on the settings router, guarded by the same same-origin check as the settings API. An existing asset SHALL return HTTP 200 with a `Content-Type` matching its file extension. An unknown path SHALL return HTTP 404 and SHALL NOT expose any file outside `src/static/`. Every asset response and the `GET /` and `GET /settings` responses SHALL include `Cache-Control: no-cache`.

#### Scenario: Existing asset

- **WHEN** the browser requests `GET /static/css/tokens.css`
- **THEN** the status is 200
- **AND** `Content-Type` is `text/css`
- **AND** `Cache-Control` is `no-cache`

#### Scenario: Cross-origin request

- **WHEN** a request for `GET /static/js/app.js` carries an `Origin` that differs from `Host`
- **THEN** the status is 403

##### Example: unknown paths

| Path | Status |
| ---- | ------ |
| `/static/nope.js` | 404 |
| `/static/../Cargo.toml` | 404 |
| `/static/%2e%2e/Cargo.toml` | 404 |


<!-- @trace
source: console-static-split
updated: 2026-11-07
code:
  - CLAUDE.md
  - src/static/js/planning/date.js
  - src/static/js/core/banner.js
  - build.rs
  - src/static/js/data/memory.js
  - src/static/js/schedule/drawer.js
  - src/settings/tests.rs
  - src/static/js/core/dom.js
  - src/settings/handlers.rs
  - src/static/css/shell.css
  - src/settings/mod.rs
  - src/static/js/settings/models.js
  - src/static/js/shell/status.js
  - docs/design/frontend.md
  - scripts/test-control-panel.cjs
  - src/static/js/core/state.js
  - src/static/css/pages.css
  - src/static/js/settings/form.js
  - src/static/index.html
  - docs/design/implementation-gap.md
  - src/settings/page.html
  - src/static/js/settings/inbox.js
  - src/static/js/settings/chat.js
  - src/static/js/shell/nav.js
  - src/static/js/data/projects.js
  - src/static/js/settings/agents.js
  - src/static/js/planning/overview.js
  - PRODUCT.md
  - Cargo.toml
  - src/static/js/data/sessions.js
  - docs/design/console.md
  - src/static/js/planning/todos.js
  - src/static/css/tokens.css
  - src/static/js/planning/calendar.js
  - src/static/js/settings/actions.js
  - src/static/js/data/nav.js
  - src/static/js/settings/state.js
  - src/static/js/app.js
  - src/static/js/schedule/list.js
  - src/static/js/shell/url.js
-->

---
### Requirement: Frontend script loading

`index.html` SHALL load every script as a classic script from an absolute `/static/js/` path, in dependency order, with scripts under `js/core/` first and `js/app.js` last. No script tag SHALL use `async`, `defer` or `type="module"`. Script files SHALL NOT contain `import` or `export` statements. Every file under `src/static/js/` SHALL be referenced by `index.html`.

#### Scenario: Page loads without script errors

- **WHEN** the page loads on any tool
- **THEN** no uncaught error is raised

#### Scenario: Load order

- **WHEN** `index.html` is parsed
- **THEN** the first script is under `/static/js/core/`
- **AND** the last script is `/static/js/app.js`

<!-- @trace
source: console-static-split
updated: 2026-11-07
code:
  - CLAUDE.md
  - src/static/js/planning/date.js
  - src/static/js/core/banner.js
  - build.rs
  - src/static/js/data/memory.js
  - src/static/js/schedule/drawer.js
  - src/settings/tests.rs
  - src/static/js/core/dom.js
  - src/settings/handlers.rs
  - src/static/css/shell.css
  - src/settings/mod.rs
  - src/static/js/settings/models.js
  - src/static/js/shell/status.js
  - docs/design/frontend.md
  - scripts/test-control-panel.cjs
  - src/static/js/core/state.js
  - src/static/css/pages.css
  - src/static/js/settings/form.js
  - src/static/index.html
  - docs/design/implementation-gap.md
  - src/settings/page.html
  - src/static/js/settings/inbox.js
  - src/static/js/settings/chat.js
  - src/static/js/shell/nav.js
  - src/static/js/data/projects.js
  - src/static/js/settings/agents.js
  - src/static/js/planning/overview.js
  - PRODUCT.md
  - Cargo.toml
  - src/static/js/data/sessions.js
  - docs/design/console.md
  - src/static/js/planning/todos.js
  - src/static/css/tokens.css
  - src/static/js/planning/calendar.js
  - src/static/js/settings/actions.js
  - src/static/js/data/nav.js
  - src/static/js/settings/state.js
  - src/static/js/app.js
  - src/static/js/schedule/list.js
  - src/static/js/shell/url.js
-->

---
### Requirement: Allowed chat topic list validation

The topic list field of an allowed chat row SHALL accept comma-separated integers and the literal `null`. Only the literal `null`, matched case-sensitively, SHALL produce a `null` entry in `thread_ids`. Empty segments SHALL be ignored. A blank field SHALL omit `thread_ids`. Any other segment, or a non-blank field that contains no segments after empty ones are ignored, SHALL be invalid. When any row is invalid, saving SHALL NOT send `PUT /settings/api/config`, applying SHALL NOT send the apply request, the Chat section SHALL become visible, the invalid field SHALL show an error below its row and receive focus, and the entered text SHALL remain.

#### Scenario: Invalid topic text blocks saving

- **GIVEN** an allowed chat row has the topic list `12a, 34`
- **WHEN** the operator selects Save
- **THEN** no `PUT /settings/api/config` request is sent
- **AND** the field shows an error and keeps `12a, 34`

#### Scenario: Invalid topic text blocks applying

- **GIVEN** an allowed chat row has the topic list `12a, 34`
- **WHEN** the operator selects Apply
- **THEN** neither `PUT /settings/api/config` nor the apply request is sent

#### Scenario: Trailing comma does not admit General

- **GIVEN** an allowed chat row has the topic list `34,`
- **WHEN** the operator saves settings
- **THEN** the submitted `thread_ids` is `[34]`

##### Example: topic list parsing

| Field | Submitted `thread_ids` |
| ----- | ---------------------- |
| blank | omitted |
| `null` | `[null]` |
| `null, 42` | `[null, 42]` |
| `34,` | `[34]` |
| `12a, 34` | blocked |
| `1.5` | blocked |
| `NULL` | blocked |
| `,` | blocked |

<!-- @trace
source: thread-list-strict-parse
updated: 2026-11-07
code:
  - scripts/test-control-panel.cjs
  - src/static/js/settings/actions.js
  - src/static/js/settings/form.js
  - src/static/js/core/dom.js
  - src/static/js/settings/chat.js
-->

---
### Requirement: Secret hints in the config response

`GET /settings/api/config` SHALL include `secret_hints` with the keys `chat.token`, `inbox.user_client_api_hash` and `inbox.todo_mcp_token`. When `source` is `store`, each value SHALL be the last four characters of the stored secret when the secret has at least eight characters, and null otherwise. When `source` is `template`, every value SHALL be null. The response SHALL NOT contain any secret in full and SHALL NOT include a hint for the MCP token.

#### Scenario: Stored bot token

- **GIVEN** the stored bot token is `123456:ABCDEFa1B2`
- **WHEN** the panel requests `GET /settings/api/config`
- **THEN** `secret_hints["chat.token"]` is `a1B2`
- **AND** the response body does not contain `123456:ABCDEFa1B2`

##### Example: hint values

| Stored value | Hint |
| ------------ | ---- |
| empty | null |
| `abc1234` | null |
| `abcd1234` | `1234` |

---
### Requirement: Settings group list

The Settings tool SHALL show a one-line summary of the current values for each group that has one, and SHALL mark a group with `未套用` when it has unsaved edits or when its saved changes are pending application in this tab. A search field SHALL filter the groups by group name, field name and collection item name (allowed chat label, agent name, model id), case-insensitively, and SHALL highlight the matching fields of the selected group. The detail column SHALL state how its changes take effect.

#### Scenario: Search a field

- **WHEN** the operator searches `摘要時間`
- **THEN** only the Inbox group is listed
- **AND** selecting it highlights the digest time field

#### Scenario: Unapplied marker

- **WHEN** the operator changes the admin id
- **THEN** the Chat group is marked `未套用`


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Read-first settings rows

In the Chat, Inbox digest and retention, Brain and System groups, each single-value field SHALL first show its name and current value with an edit control, and SHALL show its input only after the operator selects edit. Confirming SHALL keep the new value as an unapplied edit; cancelling SHALL restore the value held before editing. A field that fails validation SHALL open in edit mode with its error. The bot token SHALL show `••••` followed by its hint and `已鎖定`, or `未設定` without a hint, and SHALL accept a new value only through a replace control that opens a password input. A secret that was not replaced SHALL be submitted as the mask placeholder. The user-client API hash SHALL NOT be a row; it is entered only in the inbox connection dialog.

#### Scenario: Edit and cancel

- **GIVEN** the admin id is `123`
- **WHEN** the operator edits it to `456` and cancels
- **THEN** the field shows `123` and there are no unapplied edits

#### Scenario: Replace the bot token

- **WHEN** the operator replaces the bot token and saves
- **THEN** the submitted `chat.token` is the new value

#### Scenario: Keep the bot token

- **WHEN** the operator saves without replacing the bot token
- **THEN** the submitted `chat.token` is the mask placeholder


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Settings save bar and pending notice

While there are unsaved edits or saved changes that are not applied, the page SHALL show a bottom bar with the number of changed fields, `放棄`, `儲存` and `儲存並套用`. `儲存` SHALL save every group without sending the apply request and without a confirmation dialog, and the bar SHALL then show that saved changes take effect after a restart. `儲存並套用` SHALL open a confirmation dialog that states the restart, the handling of new Telegram messages and the 60-second wait for running work, and SHALL save every group and then send the apply request only after confirmation. When there are no unsaved edits and only saved changes are pending, `儲存` SHALL be hidden and the apply button SHALL read `套用`, opening the same confirmation dialog. `放棄` SHALL restore every field to the saved value and close open edits. While `settings_pending_apply` is true, the bar SHALL say that saved changes take effect after a restart, naming the saved groups when this tab recorded them.

#### Scenario: Count changes across groups

- **WHEN** the operator changes one field in Chat and one in System
- **THEN** the bar shows 2 changes that are not applied

#### Scenario: Pending bar after reload

- **GIVEN** settings were saved and not applied
- **WHEN** the operator reloads the page
- **THEN** the bar is shown without group names

#### Scenario: Cancel apply

- **WHEN** the operator opens `儲存並套用` and cancels the dialog
- **THEN** neither a save nor an apply request is sent

#### Scenario: Save without restart

- **WHEN** the operator changes an agent's 擅長 and chooses `儲存`
- **THEN** a save request is sent, no apply request is sent, no dialog opens, and the bar shows the saved change as pending with the apply button reading `套用`

#### Scenario: Apply pending changes later

- **GIVEN** settings were saved with `儲存` and not applied
- **WHEN** the operator chooses `套用` and confirms
- **THEN** the apply request is sent and no save request is sent


<!-- @trace
source: settings-save-without-apply
updated: 2026-12-04
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/index.html
  - views/js/settings/actions.js
  - views/js/settings/state.js
-->

---
### Requirement: Allowed chat list

The Chat section SHALL list allowed chats below its single-value fields. Each collapsed chat SHALL show its label, chat id, number of user ids and topic summary, and SHALL open its fields only after the operator selects edit. A new chat SHALL open expanded. When the allowlist is empty the section SHALL show one blank expanded row. Deleting a chat SHALL require confirmation in a dialog that names the chat. A chat with a validation error SHALL open expanded.

#### Scenario: Collapsed summary

- **GIVEN** an allowed chat labelled `工作群` with chat id `-456`, two user ids and topics `null, 42`
- **WHEN** the Chat section renders
- **THEN** the collapsed row shows `工作群`, `-456`, `2 位使用者` and the topics

#### Scenario: Cancel deletion

- **WHEN** the operator deletes `工作群` and cancels the dialog
- **THEN** the chat remains and there are no unsaved edits

---
### Requirement: Agent list

The Agent section SHALL show a searchable list in a fixed-height scrolling frame. Each agent SHALL show its name, profile and model, `good_at` text and enabled state, and SHALL expand to offer edit, enable or disable, and delete. Search SHALL match name and `good_at` text case-insensitively. Adding an agent SHALL open an empty editor at the top of the list. Deleting SHALL require confirmation in a dialog that names the agent and offers disabling instead. The section SHALL state that changes take effect on the next session after they are applied.

#### Scenario: Search by skill

- **GIVEN** agents `審查` with `good_at` `code review` and `翻譯` with `good_at` `中英翻譯`
- **WHEN** the operator searches `review`
- **THEN** only `審查` is listed

#### Scenario: Disable instead of delete

- **WHEN** the operator deletes `審查` and chooses to disable instead
- **THEN** `審查` remains and is disabled as an unapplied edit


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Shared confirmation dialog

Delete actions in the Settings tool and the apply action SHALL confirm through one accessible dialog with `role="alertdialog"`. The dialog SHALL move focus inside when opened, SHALL close on Escape and SHALL return focus to the control that opened it.

#### Scenario: Escape returns focus

- **WHEN** the operator opens the delete dialog for an agent and presses Escape
- **THEN** the dialog closes and focus returns to that agent's delete control

---
### Requirement: Setup chat detection endpoint

The system SHALL expose `POST /settings/api/setup/detect` under the same same-origin check as the settings API, accepting a `token`. When the runtime mode is running it SHALL return HTTP 409 without calling Telegram. When `token` is the mask placeholder it SHALL use the stored token. It SHALL validate the token format, call Telegram `getMe`, then call `getUpdates` with `limit` 100, `timeout` 0 and `allowed_updates` `["message"]` and without `offset`. The response SHALL contain the bot username and the chats seen, de-duplicated by chat id keeping the latest message, excluding channels, ordered newest first, each with `chat_id`, `kind`, `title`, `from_id`, `from_name` and `last_at`. The token SHALL NOT appear in the response or in logs. Requests to Telegram SHALL time out after 10 seconds.

#### Scenario: Running runtime refuses detection

- **GIVEN** the full runtime is running
- **WHEN** the panel requests `POST /settings/api/setup/detect`
- **THEN** the status is 409 and no request is sent to Telegram

#### Scenario: Updates are not acknowledged

- **WHEN** detection calls `getUpdates`
- **THEN** the request carries no `offset`

##### Example: error mapping

| Condition | Status | Message |
| --------- | ------ | ------- |
| token format invalid | 400 | `Bot token 格式不正確` |
| `getMe` returns 401 | 400 | `Bot token 無效，請到 @BotFather 確認` |
| `getUpdates` returns 409 | 400 | `這個 bot 設定了 webhook，請先移除 webhook 再偵測` |
| timeout or network error | 502 | `連不到 Telegram，請檢查網路後再試` |
| no messages | 200 | `chats` is empty |

##### Example: de-duplication

- **GIVEN** updates: private chat `10000001` at 05:00, group `-100200300` at 05:01, private chat `10000001` at 05:02, channel `-1009` at 05:03
- **WHEN** detection runs
- **THEN** `chats` is `[10000001 (05:02), -100200300 (05:01)]`

---
### Requirement: Todo type group in settings

The Settings tool SHALL list a `待辦類型` group under the System heading. Its summary SHALL read `<n> 個類型` or `尚未建立類型`. Its detail SHALL show an add field with `新增` above the type list, then list the types in order, each with its name, its todo count, rename, move up, move down and delete controls. Adding, renaming, moving and deleting SHALL call the todo type API immediately, SHALL NOT count as unsaved edits and SHALL NOT mark settings pending application; the detail column SHALL state that changes take effect immediately. A rejected name SHALL show the API `error` next to the field and keep the typed text. Deleting SHALL open the shared confirmation dialog naming the type and stating that `<n> 筆待辦會變成無類型` when its todo count is above zero. Move up SHALL be disabled on the first type and move down on the last. The group SHALL be included in the settings search by its name and type names.

#### Scenario: Add a type

- **WHEN** the operator types `工作` and selects `新增`
- **THEN** `工作` is listed and the save bar does not appear

#### Scenario: Delete warns about todos

- **GIVEN** type `工作` is used by 3 todos
- **WHEN** the operator deletes `工作`
- **THEN** the confirmation dialog names `工作` and states `3 筆待辦會變成無類型`

#### Scenario: Duplicate name stays editable

- **GIVEN** a type `工作`
- **WHEN** the operator adds `工作`
- **THEN** the error is shown next to the field and the field still contains `工作`

#### Scenario: Reorder

- **GIVEN** types `生活` then `工作`
- **WHEN** the operator moves `工作` up
- **THEN** the list shows `工作` then `生活` after reload

<!-- @trace
source: todo-types
updated: 2026-11-17
code:
  - src/db/userdata.rs
  - src/static/js/shell/url.js
  - src/static/js/settings/readfirst.js
  - src/settings/tests.rs
  - src/static/js/settings/chat.js
  - src/static/js/settings/todo-types.js
  - src/db/schema.sql
  - scripts/test-control-panel.cjs
  - src/static/index.html
  - src/static/css/pages.css
  - docs/design/frontend.md
  - src/settings/handlers.rs
  - src/static/js/settings/actions.js
-->

---
### Requirement: Loopback host check for settings APIs

Every request handled by the settings router, including the console APIs under `/api/` and `/settings/api/`, SHALL be rejected with HTTP 403 unless its `Host` header names `127.0.0.1`, `localhost` or `[::1]`, with or without a port, compared case-insensitively. A request without a `Host` header SHALL be rejected. This check SHALL apply in addition to the existing same-origin check and in both setup mode and normal mode.

#### Scenario: Rebinding host is rejected

- **WHEN** a request to `GET /api/todo-connectors` carries `Host: evil.example:8766` and `Origin: http://evil.example:8766`
- **THEN** the response is HTTP 403

#### Scenario: Loopback host is accepted

- **WHEN** a request carries `Host: 127.0.0.1:8766` and `Origin: http://127.0.0.1:8766`
- **THEN** the request is handled normally

<!-- @trace
source: settings-host-guard
updated: 2026-11-17
code:
  - src/settings/tests.rs
  - src/static/index.html
  - src/static/js/planning/calendar.js
  - src/main.rs
  - tests/setup_detect_logs.rs
  - scripts/test-control-panel.cjs
  - src/settings/handlers.rs
  - src/todo_sync/http.rs
  - src/static/css/pages.css
-->

---
### Requirement: AI fill in the connector editor

The connector dialog SHALL offer the AI suggestion on its connection step as `連線並自動設定`, and as `讓 AI 重新設定` on that step once the connector is connected or saved. It SHALL require the name and the MCP URL, showing `必填` next to an empty field without sending a request. When any of the create tool, create template, update tool, update template, id path, status or parameter fields already has a value, it SHALL first ask in the shared confirmation dialog whether to overwrite them. It SHALL read the tool list with `POST /api/todo-connectors/tools` and then send `POST /api/todo-connectors/suggest` with the form's URL, the token field when it is being entered, and the id of the connector being edited, disable the button and show `AI 分析中…` while waiting, then fill those fields and the `額外參數` cards from the response without saving, move to the mapping step, show `有 <n> 個必填參數沒有預設值，請填預設值或在類型說明中告訴大腦怎麼處理` when `n` required suggested parameters have no default, show `notes` as text, and show `儲存前請先用「試推一筆」確認外部編號路徑`. When reading the tool list fails the dialog SHALL stay on the connection step and show the error. When the suggestion fails the dialog SHALL move to the mapping step, show the error and leave every field unchanged (empty for a new connector) with the fetched tools still selectable. Filled values SHALL count as unsaved edits of the dialog only.

#### Scenario: Fill without saving

- **GIVEN** a new connector with name, URL and token entered
- **WHEN** the operator selects `連線並自動設定` and the suggestion succeeds
- **THEN** the create tool, templates, id path, status fields and parameter cards are filled and the mapping step is shown
- **AND** no create or update request for the connector is sent

#### Scenario: Ask before overwriting

- **GIVEN** the create tool field already contains `create_task`
- **WHEN** the operator selects `讓 AI 重新設定`
- **THEN** a confirmation dialog asks whether to overwrite and no suggest request is sent until confirmed

#### Scenario: Error keeps the form

- **WHEN** the suggest request returns HTTP 502 with `error`
- **THEN** the mapping step shows the error and every field keeps its previous value

#### Scenario: Required parameters without defaults are flagged

- **WHEN** the suggestion contains two required parameters with null defaults
- **THEN** the dialog shows `有 2 個必填參數沒有預設值，請填預設值或在類型說明中告訴大腦怎麼處理`

#### Scenario: Name and URL are required

- **GIVEN** the URL field is empty
- **WHEN** the operator selects `連線並自動設定`
- **THEN** `必填` is shown next to the URL field and no request is sent


<!-- @trace
source: connector-editor-redesign
updated: 2026-12-03
code:
  - controllers/todosync/controller.go
  - domain/todosync/suggest.go
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/settings/todo-sync.js
tests:
  - contract-tests/todo_connector_options_test.go
  - controllers/todosync/controller_test.go
  - domain/todosync/suggest_test.go
-->

---
### Requirement: External sync section in the Automation tool

The external sync section of the Automation tool (defined by the control-console-shell capability) SHALL show the sync interval in hours, the default connector select (`不同步` or a connector), `立即同步`, `＋ 新增外部同步` and one card per connector with edit and delete controls. The Settings tool SHALL NOT list an external sync group, and the todo types SHALL NOT be given a connector there: the types a connector applies to are chosen on the last step of the connector dialog and shown on its card. Changes SHALL call the APIs immediately, SHALL NOT count as unsaved edits, and SHALL NOT mark settings pending application. Adding or editing a connector SHALL open the three-step connector dialog defined by the todo-connector-params capability. `預覽參數` on its last step SHALL show the rendered templates. `試推一筆` SHALL first confirm in the shared dialog that a real item will be created on the external service, naming that a connector not saved yet is saved first without being enabled, then show the result and the external id or the error. Deleting a connector SHALL require confirmation naming it.

#### Scenario: Test push asks first

- **WHEN** the operator selects `試推一筆`
- **THEN** a confirmation dialog states that a real item will be created
- **AND** no test-push request is sent until the operator confirms

#### Scenario: Pick a tool from the server

- **GIVEN** the server lists `create_task` with the input fields `name` and `project_id`
- **WHEN** the operator connects in the dialog and picks `create_task` as the create tool
- **THEN** the mapping step lists `name` and `project_id` as the tool's fields

#### Scenario: Test push saves a new connector first

- **GIVEN** a connector that is not saved yet
- **WHEN** the operator confirms `試推一筆`
- **THEN** the connector is created with `enabled` false and then the test push request is sent for it

#### Scenario: Template error stays editable

- **WHEN** saving returns HTTP 400 naming an unknown placeholder
- **THEN** the error is shown next to the template and the typed template is kept

#### Scenario: Interval is saved at once

- **WHEN** the operator changes the sync interval to 5 and leaves the field
- **THEN** the panel patches `/api/todo-sync/settings` with `interval_hours` 5
- **AND** the Settings save bar stays hidden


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
### Requirement: Sync status in the external sync section

Each connector card of the external sync section SHALL show the last sync time in `scheduler.timezone`, the success and failure counts of the last run, the last error when present, the number of todos waiting to retry, and the todos held for missing parameters. The section SHALL show `立即同步`, which SHALL send `POST /api/todo-sync/run`, show `同步中…` while the status reports a run in progress, and refresh the status when the run ends. HTTP 409 SHALL show `正在同步，請稍候`.

#### Scenario: Manual sync

- **WHEN** the operator selects `立即同步`
- **THEN** the panel posts `/api/todo-sync/run` and shows `同步中…` until the status reports no run in progress

#### Scenario: Failure is visible

- **GIVEN** the last run of a connector failed 1 item with error `project_id 無效`
- **WHEN** the operator opens the external sync section
- **THEN** the connector's card shows 1 failure and `project_id 無效`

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
### Requirement: Settings navigation groups and effect labels

The settings side menu SHALL group sections as AI (`AI 總覽`, `AI Provider`, `Agent`, `大腦`), Telegram (`聊天`, `收件匣`), 待辦 (`待辦類型`) and 系統 (`連線與連接埠`, `排程器`, `日誌`), and SHALL mark a section that has unapplied changes. Each section heading SHALL state `立即生效` or `重啟後生效`. While changes that need a restart are unapplied, the page SHALL show a bar with `放棄` and `儲存並套用`. Every checkbox in settings SHALL be aligned to the right of its row.

#### Scenario: Unapplied brain change

- **WHEN** the operator changes the salutation in `大腦`
- **THEN** `大腦` in the menu shows a marker and the page shows the bar with `放棄` and `儲存並套用`


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: AI overview explains providers, agents and the brain

The settings SHALL offer `AI 總覽` showing three connected cards — AI Provider (count and install state of each), Agent (count) and 大腦 (current agent, model and salutation) — each linking to its section, followed by short answers to how to change the brain and how to use a new AI tool.

#### Scenario: Overview reflects install state

- **GIVEN** Claude Code is installed and Cursor is not
- **WHEN** the operator opens `AI 總覽`
- **THEN** the provider card shows Claude Code as installed and Cursor as not installed, and selecting `管理 AI Provider` opens that section


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Brain section shows who answers and how

The brain section SHALL contain a card `誰當大腦` with default agent, model and effort, and a card `對話方式` with the salutation, the session reset after inactivity in plain words, and a control that opens the briefing editor. It SHALL NOT contain heartbeat settings, which belong to the Automation tool.

#### Scenario: Heartbeat moved

- **WHEN** the operator opens the brain section
- **THEN** no heartbeat field is shown, and the Automation tool's `心跳` section holds the heartbeat on/off, interval and active hours


<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Inbox settings edit watched chats in place

The inbox section SHALL have tabs `私訊`, `群組`, `摘要與保留` and `帳號連線`; the `私訊` and `群組` tab labels SHALL include the number of watched chats of that kind, such as `私訊 7`. When the user account is connected, `私訊` SHALL list direct chats and `群組` SHALL list groups, each tab with a search field, the number selected, and a refresh control; the search text SHALL be shared by the two tabs and each tab SHALL list only chats of its kind, including those found by the account search. Each change SHALL save immediately through the inbox save API. The proactive advice switch SHALL be at the top of `摘要與保留`, SHALL save immediately when changed and SHALL be marked as taking effect immediately. When it is not connected, `帳號連線` SHALL offer `連接帳號`, opening a centered dialog with the steps `取得 API 金鑰`, `驗證碼`, `選對話`. When API credentials are already stored but the session is no longer valid, the section SHALL state that the account is disconnected and inbox collection is paused and SHALL offer `重新登入`, whose dialog skips the credential step, asks for the phone number, code and two-step password as needed, closes on success, and keeps the watched chats and advice setting; a `更換 API 金鑰` control SHALL reveal the credential fields.

#### Scenario: Add a watched group without a wizard

- **GIVEN** the account is connected
- **WHEN** the operator opens `群組` and ticks the group `週末登山社`
- **THEN** it is saved immediately, the page stays on `群組` and its label count grows by one

#### Scenario: Tabs list one kind each

- **GIVEN** the account has the direct chat `小美` and the group `週末登山社`
- **WHEN** the operator opens `私訊`
- **THEN** `小美` is listed and `週末登山社` is not

#### Scenario: Advice switch on the digest tab

- **WHEN** the operator opens `摘要與保留` and ticks `啟用主動建議`
- **THEN** the setting is saved immediately without `儲存並套用`

#### Scenario: Re-login after the session expired

- **GIVEN** stored API credentials, three watched chats and an expired session
- **WHEN** the operator chooses `重新登入`, enters the phone number and code
- **THEN** no credential fields are asked, the dialog closes after login, and the three watched chats are unchanged


<!-- @trace
source: inbox-watch-tabs
updated: 2026-12-03
code:
  - .impeccable/config.json
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/settings/inbox.js
  - views/js/settings/readfirst.js
-->

---
### Requirement: Setup wizard embeds the shared inbox connection

The first-run wizard's inbox step SHALL embed the same inbox connection component used by the settings dialog inside its step card, with the sub-steps `取得 API 金鑰`, `驗證碼`, `選對話`, `跳過` on the left and the primary action on the right, without opening a dialog.

#### Scenario: Wizard inbox step

- **WHEN** the wizard reaches the inbox step
- **THEN** the credential fields appear inside the step card under the sub-step bar and no dialog is opened

<!-- @trace
source: settings-redesign
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/userclient/query/status.go
  - controllers/userclient/controller.go
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/ai-overview.js
  - views/js/settings/chat.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/inbox.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
  - views/js/settings/state.js
  - views/js/shell/url.js
tests:
  - application/userclient/unit_test/query/status_test.go
  - controllers/userclient/controller_test.go
-->

---
### Requirement: Connector dialog navigation and dismissal

The connector dialog SHALL be an element with `role="dialog"` and `aria-modal="true"` titled `新增外部同步` when adding and `編輯外部同步：<name>` when editing, centered over the page; the sync interval, default connector and connector list SHALL stay on the page (the todo types a connector applies to are chosen in the dialog's last step) and the dialog SHALL NOT be rendered inline. Opening SHALL move focus to the name field, Tab SHALL stay within the dialog, and closing SHALL return focus to the control that opened it. A progress bar SHALL name the steps `連線`, `對應欄位` and `試推與儲存` and mark the current step with `aria-current="step"`; when adding, only visited steps SHALL be selectable, and when editing an existing connector every step SHALL be selectable. A fixed footer SHALL offer `上一步` from step 2 onward, `下一步` on steps 1 and 2 (`連線並自動設定` on step 1 of a connector that is not connected yet) and `儲存` on step 3. The last step SHALL summarize the connector, where an unset update tool reads `不更新` and an empty status reads `不同步`. A save error SHALL move to the step holding the offending field: template, placeholder, parameter and options source errors to step 2, name or URL errors to step 1, other errors stay on step 3. Closing by the close button, Escape or the backdrop while the form has unsaved changes SHALL first ask `放棄未儲存的變更？` in the shared confirmation dialog and SHALL stay open when cancelled. A successful save SHALL close the dialog and refresh the connector list.

#### Scenario: Add opens the dialog

- **WHEN** the operator selects `新增連接器`
- **THEN** a dialog titled `新增外部同步` opens on step `連線` with focus in the name field
- **AND** no connector editor is shown inline on the page

#### Scenario: Step 1 requires name and URL

- **GIVEN** the name field is empty
- **WHEN** the operator selects `連線並自動設定` on step `連線`
- **THEN** `必填` is shown next to the name field and the dialog stays on step `連線`

#### Scenario: Editing allows jumping to any step

- **WHEN** the operator opens an existing connector and selects `對應欄位` in the progress bar
- **THEN** the dialog shows step `對應欄位` with the four status fields

#### Scenario: Template error returns to the mapping step

- **WHEN** saving on step `試推與儲存` returns HTTP 400 naming an unknown placeholder
- **THEN** the dialog shows step `對應欄位` with the error next to the create tool

#### Scenario: Unsaved changes ask before closing

- **GIVEN** the operator has typed a URL and not saved
- **WHEN** the operator presses Escape
- **THEN** the confirmation `放棄未儲存的變更？` is shown and cancelling keeps the dialog open

#### Scenario: Summary shows defaults

- **GIVEN** no update tool and an empty `已取消` status
- **WHEN** the operator reaches step `試推與儲存`
- **THEN** the summary shows `不更新` for the update tool and `不同步` for `已取消`

<!-- @trace
source: connector-editor-redesign
updated: 2026-12-03
code:
  - controllers/todosync/controller.go
  - domain/todosync/suggest.go
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/settings/todo-sync.js
tests:
  - contract-tests/todo_connector_options_test.go
  - controllers/todosync/controller_test.go
  - domain/todosync/suggest_test.go
-->

---
### Requirement: Dialog close controls are icons

The close control at the top right of the connector dialog and of the changelog dialog SHALL show a close icon (an X drawn with inline SVG or CSS, not the text `關閉`), SHALL keep `aria-label="關閉"`, SHALL be at least 32 by 32 CSS pixels, and SHALL show a visible focus ring. Both dialogs SHALL use the same close icon style. Each control SHALL behave as before, including the connector dialog asking before discarding unsaved changes.

#### Scenario: Close icon

- **WHEN** the operator opens the connector dialog or the changelog dialog
- **THEN** its top-right close control shows an icon with no visible text
- **AND** its accessible name is `關閉`

<!-- @trace
source: connector-test-push-flow
updated: 2026-12-03
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
-->

---
### Requirement: Apply notice clears after the service recovers

After an apply request is sent, the settings page SHALL show the apply notice and the reconnect notice until the service reports `running` with `startup_complete` true and `settings_pending_apply` false. It SHALL then remove both notices and show `設定已套用` for about 4 seconds. When the service instead reports `setup` or an error after the apply, the page SHALL replace the apply notice with an error notice and SHALL NOT show `設定已套用`. Only the notices created by that apply SHALL be removed.

#### Scenario: Notice clears after restart

- **GIVEN** the operator applied settings and the apply notice is shown
- **WHEN** the status reports `running`, `startup_complete` true and `settings_pending_apply` false
- **THEN** the apply notice and the reconnect notice are removed and `設定已套用` is shown, then disappears after about 4 seconds

#### Scenario: Recovery fails

- **GIVEN** the operator applied settings and the apply notice is shown
- **WHEN** the status reports `setup`
- **THEN** an error notice replaces the apply notice and `設定已套用` is not shown

#### Scenario: Later notice is kept

- **GIVEN** the apply notice was replaced by a field error notice before the service recovered
- **WHEN** the status reports recovery
- **THEN** the field error notice stays

<!-- @trace
source: apply-notice-clears
updated: 2026-12-05
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/js/core/banner.js
  - views/js/settings/actions.js
  - views/js/shell/status.js
-->

---
### Requirement: Saving keeps settings without a field

When the settings page saves, the submitted configuration SHALL start from the complete configuration last loaded from or saved to the server and SHALL overlay only the values of the fields shown on the page, so that a setting without a field on the page is sent back with its stored value.

#### Scenario: Hidden setting keeps its value

- **GIVEN** the loaded configuration has `brain.doc_download_retention_hours` 72, which has no field on the page
- **WHEN** the operator turns off `在頂端顯示收件匣頁籤` and chooses `儲存`
- **THEN** the save request carries `brain.doc_download_retention_hours` 72 and the settings are not pending apply

<!-- @trace
source: settings-keep-hidden-fields
updated: 2026-12-05
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/js/settings/actions.js
  - views/js/settings/form.js
-->

---
### Requirement: Inbox tab visibility

The settings SHALL include `inbox.show_tab`, a boolean defaulting to true and stored with the other settings. Settings › 收件匣 SHALL show at its top a toggle `在頂端顯示收件匣頁籤`. Saving a change to this toggle SHALL take effect in the console immediately, SHALL NOT require a restart and SHALL NOT mark settings as pending apply. When it is false the top bar SHALL hide the `收件匣` tab together with its pending count; opening the Inbox tool by its URL SHALL still work, and inbox capture, digests, advice and Telegram notices SHALL be unaffected.

#### Scenario: Hide the tab

- **GIVEN** `inbox.show_tab` is true
- **WHEN** the operator turns off `在頂端顯示收件匣頁籤` and chooses `儲存`
- **THEN** the top bar no longer shows `收件匣`, no restart is requested and the settings are not pending apply

#### Scenario: Default shows the tab

- **GIVEN** a configuration that has never set `inbox.show_tab`
- **WHEN** the console loads
- **THEN** the top bar shows `收件匣`

#### Scenario: Inbox still reachable by URL

- **GIVEN** `inbox.show_tab` is false
- **WHEN** the operator opens `/?view=inbox`
- **THEN** the Inbox tool is shown

<!-- @trace
source: inbox-tab-toggle
updated: 2026-12-05
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/form.js
  - views/js/settings/state.js
  - views/js/shell/nav.js
tests:
  - application/settings/unit_test/command/save_config_test.go
  - contract-tests/inbox_show_tab_test.go
  - controllers/settings/dto/dto_test.go
  - domain/settings/config_test.go
  - domain/settings/registry_test.go
-->