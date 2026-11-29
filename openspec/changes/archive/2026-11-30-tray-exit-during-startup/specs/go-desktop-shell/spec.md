## ADDED Requirements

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

### Requirement: Double-click starts the tray build

Launching the tray build from Windows Explorer SHALL start tray mode exactly as launching it from a shell does; the command-line framework SHALL NOT show a command-line-tool notice or exit because the parent process is Explorer. Any error that ends tray mode before its log file is open SHALL be shown in an error dialog.

#### Scenario: Double-click from Explorer

- **WHEN** the operator double-clicks `telebrain-desktop.exe` in an empty folder
- **THEN** tray mode starts, creating `logs` and `telebrain.db` beside the executable

#### Scenario: Early failure is visible

- **WHEN** tray mode fails before its log file is open
- **THEN** an error dialog shows the reason
