# desktop-app-shell Specification

## Purpose

TBD - created by archiving change 'desktop-app-status-logs'. Update Purpose after archive.

## Requirements

### Requirement: App-level tools

The desktop UI SHALL present exactly eight top-level tools in a left navigation: Status, Logs, Memory, Project, Session, Schedule, Template, and Settings. The Settings tool SHALL contain the existing settings sections (including Chat, Brain, Agent, Models, and System, and any first-run simple form). Save and Apply SHALL appear only while the Settings tool is active and SHALL still submit the whole configuration. The Status, Logs, Memory, Project, Session, Schedule, and Template tools SHALL NOT show Save or Apply.

#### Scenario: Default tool from query

- **WHEN** the operator opens `/?view=status`
- **THEN** the Status tool is the active view

#### Scenario: Memory tool from query

- **WHEN** the operator opens `/?view=memory`
- **THEN** the Memory tool is the active view

#### Scenario: Project tool from query

- **WHEN** the operator opens `/?view=project`
- **THEN** the Project tool is the active view

#### Scenario: Template tool from query

- **WHEN** the operator opens `/?view=template`
- **THEN** the Template tool is the active view

#### Scenario: Settings tool keeps inner sections

- **GIVEN** the Settings tool is active
- **WHEN** the operator selects the Brain section
- **THEN** the Brain settings section is visible
- **AND** the top-level tool remains Settings

#### Scenario: Switching top-level tools does not save

- **GIVEN** the operator has edited a settings field without saving
- **WHEN** the operator selects the Status tool
- **THEN** the Status tool is visible
- **AND** the unsaved settings edit remains until Save or a full reload


<!-- @trace
source: schedule-templates
updated: 2026-09-21
code:
  - src/settings/page.html
  - src/lib.rs
  - src/schedule_templates.rs
  - init_headers.txt
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/mcp/tools.rs
  - .tmp_mcp_init.json
  - src/scheduler.rs
  - src/db/schema.sql
  - src/db/userdata.rs
  - init_body.txt
  - src/settings/tests.rs
-->

---
### Requirement: Coarse runtime status

The system SHALL expose `GET /api/status` on the same loopback listener as the settings API, guarded by the same same-origin check. The response SHALL be `ok` true, `mode` of `setup` or `running`, `reason` null when running or a non-empty setup-mode reason when in setup mode, `version` equal to the binary's Cargo package version, and `uptime_seconds` equal to the elapsed whole seconds since the settings state's start instant for this process listener. The Status tool SHALL display the mode, the version, a human-readable form of the uptime, and the setup reason when present. The Status tool SHALL NOT present separate Telegram, brain, or scheduler liveness indicators. The Status tool SHALL NOT display the config file path.

#### Scenario: Status is setup during setup mode

- **GIVEN** the application is in setup mode
- **WHEN** the Status tool requests `GET /api/status`
- **THEN** `mode` is `setup`
- **AND** `reason` is a non-empty string
- **AND** `version` is the Cargo package version
- **AND** `uptime_seconds` is a non-negative integer

#### Scenario: Status is running when the full runtime is up

- **GIVEN** the full runtime has started
- **WHEN** the Status tool requests `GET /api/status`
- **THEN** `mode` is `running`
- **AND** `reason` is null
- **AND** `version` is the Cargo package version
- **AND** `uptime_seconds` is a non-negative integer

#### Scenario: Status page shows version and uptime

- **WHEN** the Status tool is visible
- **THEN** the page shows the version string from the API
- **AND** the page shows a human-readable uptime derived from `uptime_seconds`
- **AND** when `mode` is `setup` and `reason` is non-empty, the page shows that reason under a cause label

##### Example: running snapshot

- **GIVEN** MCP is serving and Telegram polling has started and the package version is `0.2.0`
- **WHEN** `GET /api/status`
- **THEN** body includes `"ok": true`, `"mode": "running"`, `"reason": null`, `"version": "0.2.0"`, and a numeric `uptime_seconds`


<!-- @trace
source: status-page-details
updated: 2026-08-14
code:
  - src/settings/handlers.rs
  - tauri.conf.json
  - src/main.rs
  - CHANGELOG.md
  - src/tray/mod.rs
  - src/settings/page.html
  - src/tray/window.rs
  - src/settings/state.rs
  - Cargo.toml
  - src/settings/tests.rs
-->

---
### Requirement: Daily log tail

The system SHALL expose `GET /api/logs` on the same loopback listener, guarded by the same same-origin check. When today's daily log file exists under the `logs/` directory beside the config file, the response SHALL set `source` to `file` and `text` to the last 64 KiB of that file decoded as lossy UTF-8. When the file or directory does not exist, the response SHALL set `source` to `none`, `text` to an empty string, and `notice` to an operator-facing explanation that there is no log file yet or that foreground mode writes logs to the terminal. The Logs tool SHALL show `text` in a scrollable preformatted view and SHALL refresh while that tool is visible at most every 3 seconds.

#### Scenario: Tail of today's log file

- **GIVEN** today's daily log file contains more than 64 KiB
- **WHEN** the Logs tool requests `GET /api/logs`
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
source: desktop-app-status-logs
updated: 2026-08-13
code:
  - src/settings/page.html
  - src/main.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/settings/mod.rs
  - src/tray/mod.rs
  - src/tray/window.rs
  - src/settings/handlers.rs
  - src/settings/state.rs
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