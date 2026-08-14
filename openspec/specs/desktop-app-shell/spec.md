# desktop-app-shell Specification

## Purpose

TBD - created by archiving change 'desktop-app-status-logs'. Update Purpose after archive.

## Requirements

### Requirement: App-level tools

The desktop UI SHALL present exactly three top-level tools in a left navigation: Status, Logs, and Settings. The Settings tool SHALL contain the existing four settings sections (Chat, Brain, Agent, System). Save and Apply SHALL appear only while the Settings tool is active and SHALL still submit the whole configuration. The Status and Logs tools SHALL NOT show Save or Apply.

#### Scenario: Default tool from query

- **WHEN** the operator opens `/?view=status`
- **THEN** the Status tool is the active view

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