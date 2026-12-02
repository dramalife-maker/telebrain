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

---
### Requirement: Tray mode opens a maximized window on start

When tray mode finishes starting, whether launched by double-click or by the login auto-start entry with `--tray`, it SHALL open the console window maximized. Every later opening of the window, from the tray menu or from a second launch, SHALL also show it maximized. Setup mode SHALL open its settings page in the same maximized window.

#### Scenario: Double-click opens the window

- **WHEN** the operator double-clicks `telebrain-desktop.exe` and startup completes
- **THEN** the console window opens maximized and the tray icon is shown

#### Scenario: Login auto-start opens the window

- **WHEN** Windows starts telebrain through the auto-start entry with `--tray`
- **THEN** the console window opens maximized

#### Scenario: Reopen from tray

- **GIVEN** the operator closed the window to the tray
- **WHEN** the operator opens it from the tray menu
- **THEN** it opens maximized

<!-- @trace
source: desktop-window-on-start
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/server/tray_windows.go
  - services/desktop/console.go
  - services/desktop/shell_windows.go
  - services/desktop/window.go
  - services/supervisor/state.go
tests:
  - cmd/server/open_on_start_windows_test.go
  - services/desktop/console_test.go
  - services/desktop/window_test.go
-->

---
### Requirement: Reopening the window keeps the current page

Opening the console window from the tray menu or by a second launch SHALL show and focus the existing window without navigating or reloading it when the window already holds a console page, so that unsaved input on that page, such as the bot token in the setup wizard, is kept. Only when the window has no page loaded yet SHALL it load the page for the current mode (the settings page in setup mode, the status page in running mode).

#### Scenario: Reopen from the tray during the wizard

- **GIVEN** the setup wizard is open on the bot token step with a token typed but not saved, and the window was closed to the tray
- **WHEN** the operator opens the window from the tray menu
- **THEN** the window shows the same wizard step with the typed token still in the field

#### Scenario: Second launch during the wizard

- **GIVEN** the setup wizard is open with unsaved input
- **WHEN** the operator double-clicks `telebrain-desktop.exe` again
- **THEN** the existing window comes to the front on the same page and the input is kept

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
### Requirement: Executables carry the telebrain icon

The Windows executables built by `make build-desktop` and `make build`, including builds from a source copy without git metadata, SHALL embed the telebrain icon from `assets/icon.ico` as the executable's icon resource, together with version information whose product name is `telebrain` and whose file version matches the build version. The console window opened in tray mode SHALL show the same icon in its title bar, the taskbar and the task switcher.

#### Scenario: Icon in File Explorer

- **WHEN** `telebrain-desktop.exe` is built with `make build-desktop`
- **THEN** its icon resource is the telebrain icon and its version information names `telebrain` with the build version

#### Scenario: Window and taskbar icon

- **GIVEN** the tray build is running
- **WHEN** the console window opens
- **THEN** the window's title bar and taskbar button show the telebrain icon instead of the Windows default

#### Scenario: Clean source copy

- **GIVEN** a source copy produced by `git archive` with no `.git` folder
- **WHEN** it is built with `make build-desktop VERSION=<version> GIT_COMMIT=<commit>`
- **THEN** the executable still carries the telebrain icon

<!-- @trace
source: desktop-exe-icon
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - Makefile
  - README.md
  - winres/winres.json
tests:
  - winres_windows_test.go
-->

---
### Requirement: App icon is generated from versioned sources

The telebrain icon SHALL be the bubble character drawn in `assets/icon.svg` and `assets/icon-small.svg`, using only the console palette colors. `assets/icon.ico` SHALL be generated from those sources by a re-runnable step and SHALL contain the sizes 16, 20, 24, 32, 40, 48, 64, 128 and 256 pixels, using `icon-small.svg` for sizes up to 24 pixels and `icon.svg` for the rest. The tray icon, the executable icon and the console window icon SHALL all come from this file.

#### Scenario: Icon file sizes

- **WHEN** the generation step is run
- **THEN** `assets/icon.ico` contains exactly the nine listed sizes and the 16 pixel image is drawn from the small source

#### Scenario: Built executable shows the bubble icon

- **WHEN** `telebrain-desktop.exe` is built and started in tray mode
- **THEN** File Explorer, the taskbar, the window title bar and the tray show the bubble character

<!-- @trace
source: bubble-app-icon
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - Makefile
  - README.md
  - assets/icon-build.json
  - assets/icon-small.svg
  - assets/icon.ico
  - assets/icon.svg
  - assets/new.png
  - scripts/make-icon.cjs
tests:
  - assets/assets_test.go
-->