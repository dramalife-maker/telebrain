# windows-tray-mode Specification

## Purpose

TBD - created by archiving change 'add-windows-tray-mode'. Update Purpose after archive.

## Requirements

### Requirement: Tray mode activation

The system SHALL provide a `--tray` CLI flag that starts telebrain in Windows system-tray resident mode. When the flag is absent, the application SHALL behave exactly as the existing foreground console mode: logs to stdout, shutdown via Ctrl+C. The positional config path argument SHALL remain valid in both modes and SHALL take precedence over any default path.

#### Scenario: Foreground mode unchanged

- **WHEN** the user runs `telebrain` without `--tray`
- **THEN** the application runs in the foreground with stdout logging and exits on Ctrl+C, with no behavioral difference from the current release

#### Scenario: Tray mode activated

- **WHEN** the user runs `telebrain --tray`
- **THEN** no console window remains attached, a tray icon appears in the Windows notification area, and logs are written to file instead of stdout

#### Scenario: Tray mode with explicit config path

- **WHEN** the user runs `telebrain --tray path\to\my-config.yaml`
- **THEN** the application loads configuration from the given path instead of the tray-mode default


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
### Requirement: Tray menu

In tray mode the system SHALL display a tray icon with a menu containing exactly these items: open config file, open log directory, a checkable auto-start-on-login item, and exit. The open-config item SHALL open the actually loaded config file with the system default application. The open-log-directory item SHALL open the log output directory in Explorer.

#### Scenario: Open config file

- **WHEN** the user selects the open-config menu item
- **THEN** the config file that was loaded at startup opens in the system default application

#### Scenario: Open log directory

- **WHEN** the user selects the open-log-directory menu item
- **THEN** the directory containing the current log files opens in Explorer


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

In tray mode, startup failures that prevent the application from running SHALL be surfaced to the user via an error dialog before the process exits with a non-zero code, because there is no console for stderr output. This includes config parse errors and MCP server startup failures such as the configured port being already in use; a port conflict message SHALL name the affected port number. Foreground mode SHALL keep reporting errors to stderr.

#### Scenario: Port already in use

- **GIVEN** the configured MCP server port is already bound by another process
- **WHEN** the user launches `telebrain --tray`
- **THEN** an error dialog names the affected port number, the error is also written to the log file, and the process exits non-zero

#### Scenario: Config parse error in tray mode

- **WHEN** the user launches `telebrain --tray` with a malformed config file
- **THEN** an error dialog shows a summary of the parse error and the process exits non-zero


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
### Requirement: Tray-mode default config location

In tray mode, when no positional config path is given, the system SHALL default to `%APPDATA%\telebrain\config.yaml` instead of the working-directory-relative `config.yaml`. If that file does not exist, the application SHALL show an error dialog naming the expected path and exit with a non-zero code; it SHALL NOT generate a config file.

#### Scenario: Default config found

- **WHEN** the user runs `telebrain --tray` and `%APPDATA%\telebrain\config.yaml` exists
- **THEN** the application loads that file

#### Scenario: Default config missing

- **WHEN** the user runs `telebrain --tray` and `%APPDATA%\telebrain\config.yaml` does not exist
- **THEN** an error dialog names the expected path and the process exits non-zero without creating any file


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