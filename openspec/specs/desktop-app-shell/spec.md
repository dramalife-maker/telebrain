# desktop-app-shell Specification

## Purpose

TBD - created by archiving change 'desktop-app-status-logs'. Update Purpose after archive.

## Requirements

### Requirement: App-level tools

The desktop UI SHALL present exactly five top-level tools in a left navigation, in this order: Overview, Calendar, Schedule, Data, and Settings. The Data tool SHALL contain the Memory, Project and Session sections; references to the Memory, Project or Session tool in other requirements refer to those sections. The Settings tool SHALL contain the existing settings sections (including Chat, Inbox Rules, Brain, Agent, Models, System, and Logs, and any first-run simple form). Save and Apply SHALL appear only while the Settings tool is active and SHALL still submit the whole configuration. The Overview, Calendar, Schedule, and Data tools SHALL NOT show Save or Apply.

#### Scenario: Default tool from query

- **WHEN** the operator opens `/?view=overview`
- **THEN** the Overview tool is the active view

#### Scenario: Calendar tool from query

- **WHEN** the operator opens `/?view=calendar`
- **THEN** the Calendar tool is the active view

#### Scenario: Data tool from query

- **WHEN** the operator opens `/?view=data&section=project`
- **THEN** the Data tool is the active view
- **AND** the Project section is visible

#### Scenario: Settings tool keeps inner sections

- **GIVEN** the Settings tool is active
- **WHEN** the operator selects the Brain section
- **THEN** the Brain settings section is visible
- **AND** the top-level tool remains Settings

#### Scenario: Switching top-level tools does not save

- **GIVEN** the operator has edited a settings field without saving
- **WHEN** the operator selects the Overview tool
- **THEN** the Overview tool is visible
- **AND** the unsaved settings edit remains until Save or a full reload


<!-- @trace
source: daily-planning
updated: 2026-11-06
code:
  - src/settings/page.html
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - scripts/test-control-panel.cjs
  - src/schedules.rs
-->

---
### Requirement: Coarse runtime status

The system SHALL expose `GET /api/status` on the same loopback listener as the settings API, guarded by the same same-origin check. The response SHALL be `ok` true, `mode` of `setup` or `running`, `reason` null when running or a non-empty setup-mode reason when in setup mode, `version` equal to the binary's Cargo package version, `uptime_seconds` equal to the elapsed whole seconds since the settings state's start instant for this process listener, and `settings_pending_apply` as a boolean. The control panel SHALL display the mode in the status region, the version and a human-readable form of the uptime in the runtime info label, and the setup reason on the Overview tool when present. The Overview tool SHALL NOT present separate Telegram, brain, or scheduler liveness indicators. The Overview tool SHALL NOT display the config file path.

`settings_pending_apply` SHALL become true when `PUT /settings/api/config` succeeds. It SHALL be false when the process starts. While a runtime start is in progress the flag SHALL read false from the moment the listener is ready, unless a save succeeds during that start. When that start fails after the listener is ready, the flag SHALL return to its value from before the start, and SHALL stay true if a save succeeded during the start. A rejected or failed save SHALL NOT change it. A failed apply SHALL NOT change it, including when the process stays in or enters setup mode. Settings writes through any other path SHALL NOT change it.

#### Scenario: Status is setup during setup mode

- **GIVEN** the application is in setup mode
- **WHEN** the Overview tool requests `GET /api/status`
- **THEN** `mode` is `setup`
- **AND** `reason` is a non-empty string
- **AND** `version` is the Cargo package version
- **AND** `uptime_seconds` is a non-negative integer

#### Scenario: Status is running when the full runtime is up

- **GIVEN** the full runtime has started
- **WHEN** the Overview tool requests `GET /api/status`
- **THEN** `mode` is `running`
- **AND** `reason` is null
- **AND** `version` is the Cargo package version
- **AND** `uptime_seconds` is a non-negative integer

#### Scenario: Version and uptime on the runtime label

- **WHEN** the Overview tool is visible
- **THEN** the runtime info label shows the version string from the API and a human-readable uptime derived from `uptime_seconds`
- **AND** when `mode` is `setup` and `reason` is non-empty, the Overview tool shows that reason

#### Scenario: Saving marks settings as pending apply

- **GIVEN** `settings_pending_apply` is false
- **WHEN** `PUT /settings/api/config` succeeds
- **THEN** `GET /api/status` returns `settings_pending_apply` of true

#### Scenario: Rejected save leaves the flag unchanged

- **GIVEN** `settings_pending_apply` is false
- **WHEN** `PUT /settings/api/config` returns a validation error
- **THEN** `GET /api/status` returns `settings_pending_apply` of false

#### Scenario: Successful apply clears the flag

- **GIVEN** `settings_pending_apply` is true
- **WHEN** apply succeeds and the rebuilt full runtime becomes ready
- **THEN** `GET /api/status` returns `settings_pending_apply` of false

#### Scenario: Failed rebuild keeps the flag

- **GIVEN** `settings_pending_apply` is true
- **WHEN** apply fails and the process enters setup mode
- **THEN** `GET /api/status` in setup mode returns `settings_pending_apply` of true

#### Scenario: Startup failure after the listener is ready keeps the flag

- **GIVEN** `settings_pending_apply` is true
- **AND** the saved bot token is invalid
- **WHEN** apply passes preflight and the Telegram client fails to start
- **THEN** the process enters setup mode
- **AND** `GET /api/status` returns `settings_pending_apply` of true

#### Scenario: Save during startup stays pending

- **GIVEN** a runtime start is in progress and the listener is ready
- **WHEN** `PUT /settings/api/config` succeeds
- **AND** the runtime start then succeeds
- **THEN** `GET /api/status` returns `settings_pending_apply` of true

##### Example: running snapshot

- **GIVEN** MCP is serving and Telegram polling has started and the package version is `0.2.0`
- **WHEN** `GET /api/status`
- **THEN** body includes `"ok": true`, `"mode": "running"`, `"reason": null`, `"version": "0.2.0"`, a numeric `uptime_seconds`, and a boolean `settings_pending_apply`


<!-- @trace
source: console-overview-calendar
updated: 2026-11-07
code:
  - src/db/schema.sql
  - src/db/userdata.rs
  - src/static/index.html
  - src/static/js/shell/status.js
  - src/static/js/planning/overview.js
  - src/db/store.rs
  - src/static/css/pages.css
  - src/static/js/shell/nav.js
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/static/css/tokens.css
  - src/settings/tests.rs
  - docs/design/implementation-gap.md
  - scripts/test-control-panel.cjs
  - src/static/js/planning/calendar.js
  - src/static/js/planning/date.js
  - docs/design/frontend.md
  - src/static/js/planning/todos.js
-->

---
### Requirement: Daily log tail

The system SHALL expose `GET /api/logs` on the same loopback listener, guarded by the same same-origin check. When today's daily log file exists under the `logs/` directory beside the config file, the response SHALL set `source` to `file` and `text` to the last 64 KiB of that file decoded as lossy UTF-8. When the file or directory does not exist, the response SHALL set `source` to `none`, `text` to an empty string, and `notice` to an operator-facing explanation that there is no log file yet or that foreground mode writes logs to the terminal. The Logs section of the Settings tool SHALL show `text` in a scrollable preformatted view and SHALL refresh while that tool is visible at most every 3 seconds.

#### Scenario: Tail of today's log file

- **GIVEN** today's daily log file contains more than 64 KiB
- **WHEN** the Logs section of the Settings tool requests `GET /api/logs`
- **THEN** `source` is `file`
- **AND** `text` is the last 64 KiB of the file

#### Scenario: No log file in foreground mode

- **GIVEN** the application is running in foreground mode with no `logs/` directory
- **WHEN** `GET /api/logs`
- **THEN** `source` is `none`
- **AND** `notice` states that logs are in the terminal

##### Example: missing log file

- **GIVEN** no `logs/` directory beside the config path
- **WHEN** `GET /api/logs`
- **THEN** `ok` is true, `source` is `"none"`, `text` is `""`, and `notice` is non-empty


<!-- @trace
source: control-console-shell
updated: 2026-11-06
code:
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Desktop memory management tool

The Memory tool SHALL let the operator list all durable memory rows, add a row (global or with explicit chat_id and optional message_thread_id), edit a row's content in place without changing its scope, and delete a row by id. The tool SHALL call same-origin loopback REST under `/api/memories`. When the desktop settings state has no database store (for example setup mode), the tool SHALL show an unavailable notice and memory mutating requests SHALL fail without writing.

#### Scenario: List shows every scope

- **GIVEN** a global memory and a thread-scoped memory exist
- **WHEN** the Memory tool loads the list
- **THEN** both rows appear with id, content, and scope indication

#### Scenario: Edit changes only content

- **GIVEN** a memory with id `7` scoped to chat `C` thread `T` and content `舊`
- **WHEN** the operator saves content `新` for id `7`
- **THEN** that row's content is `新`
- **AND** its chat_id and message_thread_id remain `C` and `T`

#### Scenario: Unavailable without store

- **GIVEN** the application is in setup mode without a store on the settings state
- **WHEN** the operator opens the Memory tool
- **THEN** an unavailable notice is shown
- **AND** no memory row is written

<!-- @trace
source: desktop-memory-editor
updated: 2026-08-15
code:
  - src/settings/page.html
  - src/settings/tests.rs
  - src/db/userdata.rs
  - src/settings/handlers.rs
  - src/settings/state.rs
  - src/main.rs
-->