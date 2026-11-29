# go-desktop-shell Specification

## Purpose

Requires the Go reimplementation to provide a Windows system-tray resident mode, built with Wails v3 in the same process as the HTTP service, that behaves like the Rust `windows-tray-mode` capability except that a second launch brings back the existing window.

## Requirements

### Requirement: Tray mode activation

The Go executable SHALL accept a `--tray` flag that starts the HTTP service and then a Wails v3 system tray in the same process, with no console window attached. The tray build produced by `make build-desktop` SHALL start tray mode when launched without any flag, so that double-clicking it opens the tray. The console build produced by `make build` SHALL behave as the existing foreground mode when launched without `--tray`. A positional database path SHALL take precedence over the tray-mode default, which SHALL be `telebrain.db` in the directory of the running executable. When that directory is not writable, tray mode SHALL show an error dialog naming the directory and the reason and SHALL exit without using another location.

#### Scenario: Double-click opens the tray

- **WHEN** the tray build runs with no flag and no database path
- **THEN** it opens `telebrain.db` next to the executable, shows the tray icon and writes logs to files instead of stdout

#### Scenario: Explicit flag still works

- **WHEN** the tray build runs with `--tray` and no database path
- **THEN** it behaves the same as running with no flag

#### Scenario: Positional path wins

- **WHEN** the tray build runs with database path `D:\data\tb.db`
- **THEN** it opens `D:\data\tb.db`

#### Scenario: Executable directory is read-only

- **GIVEN** the directory of the tray build is not writable
- **WHEN** it runs with no database path
- **THEN** an error dialog names the directory and the reason and the process exits without creating a database elsewhere

#### Scenario: Foreground mode unchanged

- **WHEN** the console build runs without `--tray`
- **THEN** no tray icon or window is created and the contract tests keep passing


<!-- @trace
source: desktop-double-click-tray
updated: 2026-11-27
code:
  - AGENTS.md
  - CLAUDE.md
  - Makefile
  - README.md
  - cmd/server/cmd.go
  - cmd/server/startup.go
  - cmd/server/tray_other.go
  - docs/design/architecture.md
tests:
  - cmd/server/startup_test.go
-->

---
### Requirement: Tray menu and window

The tray icon SHALL be the application octopus icon. Right-click SHALL show a menu with exactly: open window, a checkable auto-start-on-login item, and exit. Left-click and the open-window item SHALL show a single native window navigated to `http://127.0.0.1:<port>/?view=status` and give it focus. Closing the window from its title bar SHALL hide it without stopping the process; showing it again SHALL reuse the same window, navigate it to the current URL when it differs, and focus it, never creating a second window.

#### Scenario: Close hides and reopen reuses

- **GIVEN** the window is visible
- **WHEN** the operator closes it from the title bar and then left-clicks the tray icon
- **THEN** the process is still running and the same window is shown and focused


<!-- @trace
source: go-desktop-shell
updated: 2026-11-24
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch4_helpers_test.go
  - contract-tests/close_topic_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/project_system_test.go
  - contract-tests/task_routing_test.go
-->

---
### Requirement: Single instance brings back the window

Tray mode SHALL hold a named mutex. When a second `--tray` launch finds the mutex held, it SHALL ask the running instance to show and focus its window, then exit with code zero without starting another HTTP service. After a forced kill the next launch SHALL start normally.

#### Scenario: Second launch

- **GIVEN** a tray instance is running with its window hidden
- **WHEN** the operator launches `--tray` again
- **THEN** the running instance's window is shown and focused and the new process exits


<!-- @trace
source: go-desktop-shell
updated: 2026-11-24
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch4_helpers_test.go
  - contract-tests/close_topic_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/project_system_test.go
  - contract-tests/task_routing_test.go
-->

---
### Requirement: Graceful shutdown from tray

The tray exit item SHALL run the same shutdown path as Ctrl+C in foreground mode: stop Telegram polling and background tasks, close brain sessions and agent processes, stop the HTTP service, then exit, bounded by a timeout.

#### Scenario: Exit while a turn is running

- **WHEN** the operator selects exit while an agent turn is in flight
- **THEN** the agent process tree is terminated and the HTTP port is released before the process exits


<!-- @trace
source: go-desktop-shell
updated: 2026-11-24
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch4_helpers_test.go
  - contract-tests/close_topic_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/project_system_test.go
  - contract-tests/task_routing_test.go
-->

---
### Requirement: Tray-mode logs and failures

Tray mode SHALL write logs to daily-rotated files in a `logs/` directory beside the database file. When the directory cannot be created, or when an irrecoverable failure occurs outside setup mode, tray mode SHALL show an error dialog and exit with a non-zero code. When the application enters setup mode for any reason, tray mode SHALL open and focus the window at `?view=settings` without a dialog and SHALL NOT exit.

#### Scenario: Setup mode opens settings

- **GIVEN** the database has no loadable settings
- **WHEN** tray mode starts
- **THEN** the window opens at `?view=settings`, no dialog is shown and the process keeps running


<!-- @trace
source: go-desktop-shell
updated: 2026-11-24
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch4_helpers_test.go
  - contract-tests/close_topic_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/project_system_test.go
  - contract-tests/task_routing_test.go
-->

---
### Requirement: Auto-start on login

The auto-start item SHALL write or remove the per-user value `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\telebrain` containing the quoted current executable path followed by `--tray`, without administrator rights. Its check state SHALL reflect the registry value at startup and toggling SHALL apply immediately.

#### Scenario: Toggle auto-start

- **WHEN** the operator checks and then unchecks the item
- **THEN** the registry value is written with the executable path and `--tray`, then removed

<!-- @trace
source: go-desktop-shell
updated: 2026-11-24
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch4_helpers_test.go
  - contract-tests/close_topic_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/project_system_test.go
  - contract-tests/task_routing_test.go
-->

---
### Requirement: Shutdown during startup is a clean exit

When the operator exits from the tray, presses Ctrl+C in foreground mode, or Windows ends the session while the server is still starting, the resulting cancellation SHALL be treated as a normal stop: no error dialog SHALL be shown, the process SHALL exit with code zero, and the log SHALL record a normal stop. Errors that are not caused by that shutdown SHALL still be reported as before.

#### Scenario: Exit while the greeting is being sent

- **GIVEN** the server is sending its startup greeting
- **WHEN** the operator chooses exit from the tray
- **THEN** no error dialog appears and the process exits with code zero

#### Scenario: Real startup failure still reported

- **GIVEN** the bot token is rejected by Telegram during startup
- **WHEN** startup fails without any shutdown request
- **THEN** the failure is reported as before


<!-- @trace
source: tray-exit-during-startup
updated: 2026-11-30
code:
  - AGENTS.md
  - CHANGELOG.md
  - cmd/server/cmd.go
  - cmd/server/startup.go
  - cmd/server/tray_windows.go
  - main.go
  - pkg/go.mod
  - pkg/rdbms/interrupted.go
  - services/desktop/lifecycle.go
tests:
  - cmd/server/startup_stop_windows_test.go
  - cmd/server/startup_test.go
  - cmd/server/tray_report_windows_test.go
  - main_test.go
  - pkg/rdbms/interrupted_test.go
  - services/desktop/lifecycle_database_test.go
  - services/desktop/lifecycle_stop_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/supervisor_test.go
-->

---
### Requirement: Double-click starts the tray build

Launching the tray build from Windows Explorer SHALL start tray mode exactly as launching it from a shell does; the command-line framework SHALL NOT show a command-line-tool notice or exit because the parent process is Explorer. Any error that ends tray mode before its log file is open SHALL be shown in an error dialog.

#### Scenario: Double-click from Explorer

- **WHEN** the operator double-clicks `telebrain-desktop.exe` in an empty folder
- **THEN** tray mode starts, creating `logs` and `telebrain.db` beside the executable

#### Scenario: Early failure is visible

- **WHEN** tray mode fails before its log file is open
- **THEN** an error dialog shows the reason

<!-- @trace
source: tray-exit-during-startup
updated: 2026-11-30
code:
  - AGENTS.md
  - CHANGELOG.md
  - cmd/server/cmd.go
  - cmd/server/startup.go
  - cmd/server/tray_windows.go
  - main.go
  - pkg/go.mod
  - pkg/rdbms/interrupted.go
  - services/desktop/lifecycle.go
tests:
  - cmd/server/startup_stop_windows_test.go
  - cmd/server/startup_test.go
  - cmd/server/tray_report_windows_test.go
  - main_test.go
  - pkg/rdbms/interrupted_test.go
  - services/desktop/lifecycle_database_test.go
  - services/desktop/lifecycle_stop_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/supervisor_test.go
-->