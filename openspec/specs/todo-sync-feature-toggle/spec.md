# todo-sync-feature-toggle Specification

## Purpose

A master switch that makes external todo sync an experimental feature, off by default, without losing its data.

## Requirements

### Requirement: External sync is off unless enabled

The setting `features.todo_sync` SHALL decide whether external todo sync is available. It SHALL be stored in `app_settings`, read as false when no row exists, returned and accepted by `GET`/`PUT /settings/api/config` as `features.todo_sync`, and kept unchanged by a `PUT` that omits it. A saved change SHALL take effect without restarting telebrain or applying settings.

#### Scenario: Default is off

- **GIVEN** a database with no `features.todo_sync` row
- **WHEN** the console requests `GET /settings/api/config`
- **THEN** `features.todo_sync` is false

#### Scenario: Omitted field keeps the value

- **GIVEN** `features.todo_sync` is true
- **WHEN** a `PUT /settings/api/config` body has no `features` field
- **THEN** `features.todo_sync` stays true


<!-- @trace
source: todo-sync-feature-toggle
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/todosync/query/feature.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/middleware/feature.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/todosync/feature.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/mcp/todo_tools.go
  - services/todosync/engine.go
  - services/todosync/runner.go
  - telebrain-desktop_v0.13.0.zip
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/url.js
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/todosync/unit_test/query/feature_test.go
  - contract-tests/batch7_helpers_test.go
  - contract-tests/schedule_draft_suggest_test.go
  - contract-tests/todo_connector_options_test.go
  - contract-tests/todo_connectors_test.go
  - contract-tests/todo_sync_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/settings_test.go
  - database/repository/todo_sync_switch_test.go
  - domain/settings/config_test.go
  - domain/settings/registry_test.go
  - routers/sync_routes_test.go
  - services/mcp/todo_tools_test.go
  - services/todosync/engine_test.go
  - services/todosync/options_test.go
  - services/todosync/runner_switch_test.go
-->

---
### Requirement: Disabled sync does not run

While `features.todo_sync` is false, the sync runner SHALL NOT refresh parameter options and SHALL NOT push todos in its rounds, and SHALL keep waiting for the next round. A round already running when the setting is turned off SHALL finish. When the setting is turned on, the next round SHALL refresh and push as before, including todos created or changed while it was off. When the setting cannot be read, the round SHALL be skipped.

#### Scenario: Round skipped while off

- **GIVEN** `features.todo_sync` is false and a connector is enabled
- **WHEN** a sync round is due
- **THEN** no connector tool is called

#### Scenario: Resumes when turned on

- **GIVEN** a todo was created while `features.todo_sync` was false
- **WHEN** the setting is turned on and the next round runs
- **THEN** the todo is pushed to its connector


<!-- @trace
source: todo-sync-feature-toggle
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/todosync/query/feature.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/middleware/feature.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/todosync/feature.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/mcp/todo_tools.go
  - services/todosync/engine.go
  - services/todosync/runner.go
  - telebrain-desktop_v0.13.0.zip
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/url.js
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/todosync/unit_test/query/feature_test.go
  - contract-tests/batch7_helpers_test.go
  - contract-tests/schedule_draft_suggest_test.go
  - contract-tests/todo_connector_options_test.go
  - contract-tests/todo_connectors_test.go
  - contract-tests/todo_sync_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/settings_test.go
  - database/repository/todo_sync_switch_test.go
  - domain/settings/config_test.go
  - domain/settings/registry_test.go
  - routers/sync_routes_test.go
  - services/mcp/todo_tools_test.go
  - services/todosync/engine_test.go
  - services/todosync/options_test.go
  - services/todosync/runner_switch_test.go
-->

---
### Requirement: Disabled sync API is refused

While `features.todo_sync` is false, every request under `/api/todo-connectors` and `/api/todo-sync` SHALL return HTTP 409 with `{"ok":false,"error":"外部同步未開啟"}` and SHALL NOT change any data or call any connector.

#### Scenario: Manual run refused

- **GIVEN** `features.todo_sync` is false
- **WHEN** the console posts `POST /api/todo-sync/run`
- **THEN** the response is HTTP 409 with `外部同步未開啟` and no round runs

#### Scenario: Enabled API works

- **GIVEN** `features.todo_sync` is true
- **WHEN** the console requests `GET /api/todo-connectors`
- **THEN** the connectors are listed as before


<!-- @trace
source: todo-sync-feature-toggle
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/todosync/query/feature.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/middleware/feature.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/todosync/feature.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/mcp/todo_tools.go
  - services/todosync/engine.go
  - services/todosync/runner.go
  - telebrain-desktop_v0.13.0.zip
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/url.js
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/todosync/unit_test/query/feature_test.go
  - contract-tests/batch7_helpers_test.go
  - contract-tests/schedule_draft_suggest_test.go
  - contract-tests/todo_connector_options_test.go
  - contract-tests/todo_connectors_test.go
  - contract-tests/todo_sync_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/settings_test.go
  - database/repository/todo_sync_switch_test.go
  - domain/settings/config_test.go
  - domain/settings/registry_test.go
  - routers/sync_routes_test.go
  - services/mcp/todo_tools_test.go
  - services/todosync/engine_test.go
  - services/todosync/options_test.go
  - services/todosync/runner_switch_test.go
-->

---
### Requirement: Disabled sync is hidden

While `features.todo_sync` is false, the console SHALL hide the `外部同步` item and panel of the Automation tool and the connector parameter area of the todo editor, and the brain todo tools SHALL NOT list connectors or the parameter definitions of connectors and the confirmation card SHALL NOT show connector warnings. Parameter values already stored on a todo SHALL still be listed and accepted, so they are kept for when sync is turned on. The console SHALL re-read the setting when it loads and on each `settings` live event; when the Automation tool shows the external sync panel at the moment the setting is turned off, it SHALL switch to its first item. A 409 from the sync API SHALL be treated by the todo editor as having no connector, without an error message.

#### Scenario: Hidden while off

- **GIVEN** `features.todo_sync` is false
- **WHEN** the operator opens the Automation tool and a todo editor
- **THEN** there is no `外部同步` item and no connector parameter area

#### Scenario: Shown after enabling

- **WHEN** the operator enables the setting and saves
- **THEN** the `外部同步` item appears without reloading the page

#### Scenario: Brain sees no connector

- **GIVEN** `features.todo_sync` is false and the todo type `工作` has a connector with parameters
- **WHEN** the brain lists todo types
- **THEN** the result has no connector or parameter information for `工作`


<!-- @trace
source: todo-sync-feature-toggle
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/todosync/query/feature.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/middleware/feature.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/todosync/feature.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/mcp/todo_tools.go
  - services/todosync/engine.go
  - services/todosync/runner.go
  - telebrain-desktop_v0.13.0.zip
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/url.js
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/todosync/unit_test/query/feature_test.go
  - contract-tests/batch7_helpers_test.go
  - contract-tests/schedule_draft_suggest_test.go
  - contract-tests/todo_connector_options_test.go
  - contract-tests/todo_connectors_test.go
  - contract-tests/todo_sync_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/settings_test.go
  - database/repository/todo_sync_switch_test.go
  - domain/settings/config_test.go
  - domain/settings/registry_test.go
  - routers/sync_routes_test.go
  - services/mcp/todo_tools_test.go
  - services/todosync/engine_test.go
  - services/todosync/options_test.go
  - services/todosync/runner_switch_test.go
-->

---
### Requirement: Experimental features section

The settings page SHALL offer a section `實驗功能` in the `系統` group with a checkbox `外部同步（實驗）` bound to `features.todo_sync` and the help text `讓待辦同步到外部 MCP 服務。設定流程仍在改進，預設關閉；關閉時保留既有設定`. The checkbox SHALL be saved with the settings form.

#### Scenario: Toggle saved

- **WHEN** the operator checks `外部同步（實驗）` and saves
- **THEN** the save request carries `features.todo_sync` true


<!-- @trace
source: todo-sync-feature-toggle
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/todosync/query/feature.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/middleware/feature.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/todosync/feature.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/mcp/todo_tools.go
  - services/todosync/engine.go
  - services/todosync/runner.go
  - telebrain-desktop_v0.13.0.zip
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/url.js
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/todosync/unit_test/query/feature_test.go
  - contract-tests/batch7_helpers_test.go
  - contract-tests/schedule_draft_suggest_test.go
  - contract-tests/todo_connector_options_test.go
  - contract-tests/todo_connectors_test.go
  - contract-tests/todo_sync_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/settings_test.go
  - database/repository/todo_sync_switch_test.go
  - domain/settings/config_test.go
  - domain/settings/registry_test.go
  - routers/sync_routes_test.go
  - services/mcp/todo_tools_test.go
  - services/todosync/engine_test.go
  - services/todosync/options_test.go
  - services/todosync/runner_switch_test.go
-->

---
### Requirement: Sync data is kept while disabled

Turning `features.todo_sync` off SHALL NOT delete or change connectors, parameter options, sync links, sync runs or sync settings.

#### Scenario: Data survives a toggle

- **GIVEN** connector `fxg_notion` with sync links
- **WHEN** the setting is turned off and on again
- **THEN** `fxg_notion` and its links are unchanged

<!-- @trace
source: todo-sync-feature-toggle
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/settings/command/save_config.go
  - application/settings/dto/dto.go
  - application/todosync/query/feature.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/middleware/feature.go
  - controllers/settings/controller.go
  - controllers/settings/dto/dto.go
  - domain/settings/config.go
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - domain/todosync/feature.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/mcp/todo_tools.go
  - services/todosync/engine.go
  - services/todosync/runner.go
  - telebrain-desktop_v0.13.0.zip
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/planning/todos.js
  - views/js/schedule/automation.js
  - views/js/settings/actions.js
  - views/js/settings/form.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/url.js
tests:
  - application/settings/unit_test/command/save_config_test.go
  - application/todosync/unit_test/query/feature_test.go
  - contract-tests/batch7_helpers_test.go
  - contract-tests/schedule_draft_suggest_test.go
  - contract-tests/todo_connector_options_test.go
  - contract-tests/todo_connectors_test.go
  - contract-tests/todo_sync_test.go
  - controllers/settings/dto/dto_test.go
  - database/repository/settings_test.go
  - database/repository/todo_sync_switch_test.go
  - domain/settings/config_test.go
  - domain/settings/registry_test.go
  - routers/sync_routes_test.go
  - services/mcp/todo_tools_test.go
  - services/todosync/engine_test.go
  - services/todosync/options_test.go
  - services/todosync/runner_switch_test.go
-->