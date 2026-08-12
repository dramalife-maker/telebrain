## MODIFIED Requirements

### Requirement: Tray menu

In tray mode the system SHALL display a tray icon with a menu containing exactly these items: open config file, open log directory, open settings page, a checkable auto-start-on-login item, and exit. The open-config item SHALL open the actually loaded config file with the system default application. The open-log-directory item SHALL open the log output directory in Explorer. The open-settings-page item SHALL open a native window navigated to the current settings page URL and give it input focus.

#### Scenario: Open config file

- **WHEN** the user selects the open-config menu item
- **THEN** the config file that was loaded at startup opens in the system default application

#### Scenario: Open log directory

- **WHEN** the user selects the open-log-directory menu item
- **THEN** the directory containing the current log files opens in Explorer

#### Scenario: Open settings page from tray menu

- **WHEN** the user selects the open-settings-page menu item while the application is running normally with a valid config
- **THEN** a native window opens navigated to `http://127.0.0.1:<port>/settings` using the currently configured MCP port, and the window takes focus

### Requirement: Startup errors surfaced in tray mode

When a startup or runtime failure causes the application to enter setup mode — config missing, config invalid, the configured MCP port already in use, or a runtime failure such as an invalid Telegram token — tray mode SHALL automatically open and focus a native window navigated to the setup-mode settings page URL. Tray mode SHALL NOT show a message-box dialog for these cases, and the process SHALL NOT exit. When a background failure leaves the application unable to continue running at all (an irrecoverable failure outside setup mode's handling), tray mode SHALL show an error dialog summarizing the failure and then exit with a non-zero code.

#### Scenario: Settings window shown on setup mode entry

- **GIVEN** the application enters setup mode for any reason (config missing, config invalid, port conflict, or runtime startup failure)
- **WHEN** setup mode starts
- **THEN** a native window automatically opens and takes focus, navigated to the setup-mode settings page URL, and no message-box dialog is shown

#### Scenario: Irrecoverable background failure still surfaces a dialog and exits

- **GIVEN** a background failure occurs that the application cannot recover from outside setup mode's handling
- **WHEN** the failure is reported
- **THEN** an error dialog summarizing the failure is shown and the process exits with a non-zero code

### Requirement: Tray-mode default config location

In tray mode, when no positional config path is given, the system SHALL default to `%APPDATA%\telebrain\config.yaml` instead of the working-directory-relative `config.yaml`. If that file does not exist, the application SHALL enter setup mode at that path and automatically show the settings window navigated to the setup-mode URL; it SHALL NOT generate a config file and SHALL NOT exit.

#### Scenario: Default config found

- **WHEN** the user runs `telebrain --tray` and `%APPDATA%\telebrain\config.yaml` exists
- **THEN** the application loads that file

#### Scenario: Default config missing

- **WHEN** the user runs `telebrain --tray` and `%APPDATA%\telebrain\config.yaml` does not exist
- **THEN** the application enters setup mode, a native window automatically opens navigated to the setup-mode settings page URL, the expected path appears in the log, no config file is created, and the process does not exit
