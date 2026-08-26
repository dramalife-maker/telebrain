# windows-tray-mode Specification

## Purpose

TBD - created by archiving change 'add-windows-tray-mode'. Update Purpose after archive.

## Requirements

### Requirement: Tray mode activation

The system SHALL provide a `--tray` CLI flag that starts telebrain in Windows system-tray resident mode. When the flag is absent, the application SHALL behave exactly as the existing foreground console mode: logs to stdout, shutdown via Ctrl+C. The positional database path argument SHALL remain valid in both modes and SHALL take precedence over any default path.

#### Scenario: Foreground mode unchanged

- **WHEN** the user runs `telebrain` without `--tray`
- **THEN** the application runs in the foreground with stdout logging and exits on Ctrl+C, with no behavioral difference from the current release aside from loading settings from SQLite

#### Scenario: Tray mode activated

- **WHEN** the user runs `telebrain --tray`
- **THEN** no console window remains attached, a tray icon appears in the Windows notification area, and logs are written to file instead of stdout

#### Scenario: Tray mode with explicit database path

- **WHEN** the user runs `telebrain --tray path\to\telebrain.db`
- **THEN** the application uses that SQLite database path instead of the tray-mode default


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
### Requirement: Tray menu

In tray mode the system SHALL display a tray icon with a menu containing exactly these items: open window, a checkable auto-start-on-login item, and exit. The menu SHALL NOT contain items that open the config file or the log directory. The open-window item SHALL open a native window navigated to the current app-shell URL and give it input focus. A left-button click on the tray icon SHALL perform the same open-window action. The menu SHALL appear on right-click and SHALL NOT appear on left-click.

#### Scenario: Open window from tray menu while running

- **WHEN** the user selects the open-window menu item while the application is running normally with a valid config
- **THEN** a native window opens navigated to `http://127.0.0.1:<port>/?view=status` using the currently configured MCP port, and the window takes focus

#### Scenario: Left click opens the window

- **WHEN** the user left-clicks the tray icon while a shared URL is available
- **THEN** a native window opens navigated to that URL and takes focus
- **AND** the tray menu is not shown

#### Scenario: Right click shows the reduced menu

- **WHEN** the user right-clicks the tray icon
- **THEN** the menu contains open window, auto-start, and exit
- **AND** the menu does not contain open-config or open-log-directory items

#### Scenario: Menu has no config or log-folder items

- **WHEN** the tray menu is shown
- **THEN** no item opens the config file in an external editor
- **AND** no item opens the log directory in Explorer


<!-- @trace
source: simplify-tray-menu
updated: 2026-08-13
code:
  - src/tray/mod.rs
  - src/settings/page.html
  - src/main.rs
  - src/settings/handlers.rs
  - src/settings/mod.rs
  - src/settings/tests.rs
  - src/settings/state.rs
  - src/tray/window.rs
-->

---
### Requirement: Single instance in tray mode

Tray mode SHALL enforce a single running instance using a named mutex. When a second instance starts while one is already running, the new process SHALL show a dialog stating that telebrain is already running and then exit, without disturbing the running instance.

#### Scenario: Duplicate launch

- **GIVEN** a telebrain tray instance is already running
- **WHEN** the user launches `telebrain --tray` again
- **THEN** the new process shows a dialog stating telebrain is already running, exits after the dialog is dismissed, and the original instance keeps running

#### Scenario: Restart after kill

- **GIVEN** a previous tray instance was terminated forcibly
- **WHEN** the user launches `telebrain --tray`
- **THEN** a new instance starts normally because the OS has released the abandoned mutex


<!-- @trace
source: add-windows-tray-mode
updated: 2026-08-11
code:
  - src/chat/telegram.rs
  - src/lib.rs
  - src/main.rs
  - src/mcp/server.rs
  - src/tray/mod.rs
  - src/agents/profiles/mod.rs
  - examples/mcp_smoke.rs
  - src/agents/profile.rs
  - src/agents/profiles/codex.rs
  - src/tray/mutex.rs
  - src/cli.rs
  - src/config.rs
  - src/tray/autostart.rs
  - Cargo.toml
  - src/agents/acp.rs
-->

---
### Requirement: Graceful shutdown from tray

Selecting the exit menu item SHALL trigger the same graceful shutdown path as Ctrl+C in foreground mode: the message loop stops, brain sessions are closed, agent backends are terminated, and only then does the process exit. In tray mode the application SHALL NOT depend on console control signals for shutdown.

#### Scenario: Exit via tray menu

- **WHEN** the user selects the exit menu item while dispatches are in flight
- **THEN** the application completes its existing shutdown sequence (brain session closed, backends closed, MCP server stopped) before the process terminates


<!-- @trace
source: add-windows-tray-mode
updated: 2026-08-11
code:
  - src/chat/telegram.rs
  - src/lib.rs
  - src/main.rs
  - src/mcp/server.rs
  - src/tray/mod.rs
  - src/agents/profiles/mod.rs
  - examples/mcp_smoke.rs
  - src/agents/profile.rs
  - src/agents/profiles/codex.rs
  - src/tray/mutex.rs
  - src/cli.rs
  - src/config.rs
  - src/tray/autostart.rs
  - Cargo.toml
  - src/agents/acp.rs
-->

---
### Requirement: File logging in tray mode

In tray mode the system SHALL write tracing output to daily-rotated log files under a `logs/` directory next to the loaded config file. If the log directory cannot be created, startup SHALL fail with a surfaced error. Foreground mode SHALL continue to write logs to stdout only.

#### Scenario: Logs written to file

- **WHEN** the application runs with `--tray`
- **THEN** log records appear in daily-rotated files under the `logs/` directory beside the config file and no console output is produced

#### Scenario: Log directory creation fails

- **WHEN** the `logs/` directory cannot be created at startup
- **THEN** startup aborts and the error is surfaced to the user via a dialog, exiting with a non-zero code


<!-- @trace
source: add-windows-tray-mode
updated: 2026-08-11
code:
  - src/chat/telegram.rs
  - src/lib.rs
  - src/main.rs
  - src/mcp/server.rs
  - src/tray/mod.rs
  - src/agents/profiles/mod.rs
  - examples/mcp_smoke.rs
  - src/agents/profile.rs
  - src/agents/profiles/codex.rs
  - src/tray/mutex.rs
  - src/cli.rs
  - src/config.rs
  - src/tray/autostart.rs
  - Cargo.toml
  - src/agents/acp.rs
-->

---
### Requirement: Startup errors surfaced in tray mode

When a startup or runtime failure causes the application to enter setup mode — config missing, config invalid, the configured MCP port already in use, or a runtime failure such as an invalid Telegram token — tray mode SHALL automatically open and focus a native window navigated to the setup-mode app-shell URL with the Settings tool selected (`?view=settings`). Tray mode SHALL NOT show a message-box dialog for these cases, and the process SHALL NOT exit. When a background failure leaves the application unable to continue running at all (an irrecoverable failure outside setup mode's handling), tray mode SHALL show an error dialog summarizing the failure and then exit with a non-zero code.

#### Scenario: Settings window shown on setup mode entry

- **GIVEN** the application enters setup mode for any reason (config missing, config invalid, port conflict, or runtime startup failure)
- **WHEN** setup mode starts
- **THEN** a native window automatically opens and takes focus, navigated to the setup-mode URL with `view=settings`, and no message-box dialog is shown

#### Scenario: Irrecoverable background failure still surfaces a dialog and exits

- **GIVEN** a background failure occurs that the application cannot recover from outside setup mode's handling
- **WHEN** the failure is reported
- **THEN** an error dialog summarizing the failure is shown and the process exits with a non-zero code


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
### Requirement: Tray-mode default config location

In tray mode, when no positional database path is given, the system SHALL default to `%APPDATA%\telebrain\telebrain.db` instead of a working-directory-relative database. If that database has no loadable settings (and no successful one-shot YAML import), the application SHALL enter setup mode for that database path and automatically show the native window navigated to the setup-mode app-shell URL with the Settings tool selected; it SHALL NOT invent settings rows automatically beyond schema application and optional YAML import, and it SHALL NOT exit.

#### Scenario: Default database with settings found

- **WHEN** the user runs `telebrain --tray` and `%APPDATA%\telebrain\telebrain.db` has loadable settings
- **THEN** the application loads settings from that database

#### Scenario: Default database missing settings

- **WHEN** the user runs `telebrain --tray` and `%APPDATA%\telebrain\telebrain.db` has no loadable settings
- **THEN** the application enters setup mode, a native window automatically opens navigated to the setup-mode URL with `view=settings`, the expected database path appears in the log, and the process does not exit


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
### Requirement: Auto-start on login

The system SHALL provide a checkable tray menu item that registers or removes the current executable (with `--tray`) under the per-user registry value `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\telebrain`. The checkbox state SHALL reflect the registry at startup, and toggling it SHALL apply immediately. Registration MUST NOT require administrator privileges.

#### Scenario: Enable auto-start

- **WHEN** the user checks the auto-start menu item
- **THEN** the registry value `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\telebrain` is written with the current executable path plus `--tray`, and telebrain starts in tray mode on next login

#### Scenario: Disable auto-start

- **GIVEN** auto-start is currently enabled
- **WHEN** the user unchecks the auto-start menu item
- **THEN** the registry value is removed and telebrain no longer starts at login

#### Scenario: Checkbox reflects registry at startup

- **GIVEN** the registry value was changed externally
- **WHEN** a tray instance starts
- **THEN** the checkbox state matches the presence of the registry value

<!-- @trace
source: add-windows-tray-mode
updated: 2026-08-11
code:
  - src/chat/telegram.rs
  - src/lib.rs
  - src/main.rs
  - src/mcp/server.rs
  - src/tray/mod.rs
  - src/agents/profiles/mod.rs
  - examples/mcp_smoke.rs
  - src/agents/profile.rs
  - src/agents/profiles/codex.rs
  - src/tray/mutex.rs
  - src/cli.rs
  - src/config.rs
  - src/tray/autostart.rs
  - Cargo.toml
  - src/agents/acp.rs
-->

---
### Requirement: Close button hides the window to the tray

In tray mode, when the operator closes the native desktop window via the title-bar close button, the system SHALL hide that window and SHALL NOT exit the process. The tray icon SHALL remain. Telegram polling, the brain session, and the scheduler SHALL continue if they were running. The operator SHALL be able to show that same window again via the tray open-window action and via a left-click on the tray icon. Re-showing SHALL reuse the existing window (including a hidden one): the system SHALL show it, give it input focus, and navigate it to the current shared app-shell URL when that URL differs from the window's current location. The system SHALL NOT destroy the existing window in order to create another window with the same label. The system SHALL NOT report a failure to create a settings window because a window with that label already exists. Only the tray exit item SHALL perform graceful shutdown and terminate the process.

#### Scenario: Title-bar close hides the window

- **GIVEN** the desktop window is visible and the full runtime is running
- **WHEN** the operator clicks the title-bar close button
- **THEN** the window is no longer visible
- **AND** the tray icon remains
- **AND** the process does not exit

#### Scenario: Window can be opened again after close

- **GIVEN** the operator has closed the desktop window with the title-bar close button
- **WHEN** the operator selects the tray open-window item
- **THEN** the same native window becomes visible
- **AND** it is navigated to the current shared app-shell URL when that URL differs from the window's current location
- **AND** it takes focus
- **AND** the process is still the same running instance
- **AND** the system does not create a second window with the settings label

#### Scenario: Left click re-shows the hidden window

- **GIVEN** the operator has closed the desktop window with the title-bar close button
- **WHEN** the operator left-clicks the tray icon
- **THEN** the same native window becomes visible and takes focus
- **AND** the system does not report that creating the settings window failed because the label already exists

#### Scenario: Open-window while the window is already visible

- **GIVEN** the desktop window is already visible
- **WHEN** the operator selects the tray open-window item or left-clicks the tray icon
- **THEN** the existing window takes focus
- **AND** the system does not create a second window with the settings label

#### Scenario: Tray exit still terminates

- **GIVEN** the desktop window was hidden with the title-bar close button
- **WHEN** the operator selects the tray exit item
- **THEN** the application completes its existing shutdown sequence and the process exits


<!-- @trace
source: show-existing-tray-window
updated: 2026-08-15
code:
  - src/tray/window.rs
-->

---
### Requirement: Tray icon matches the application icon

In tray mode the tray icon SHALL use the application's default window icon (the same octopus asset bundled for the executable and installer). The tray icon SHALL NOT be a solid-color placeholder square.

#### Scenario: Tray shows the octopus icon

- **WHEN** the application starts in tray mode
- **THEN** the notification-area icon is the application octopus icon
- **AND** it is not a solid blue square

#### Scenario: Missing default icon fails tray setup

- **GIVEN** the application has no default window icon
- **WHEN** tray icon construction runs
- **THEN** construction fails
- **AND** the process does not fall back to a solid-color placeholder

<!-- @trace
source: tray-octopus-icon
updated: 2026-08-14
code:
  - tauri.conf.json
  - src/main.rs
  - src/tray/mod.rs
  - Cargo.toml
  - src/tray/window.rs
  - CHANGELOG.md
-->