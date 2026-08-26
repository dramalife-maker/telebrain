## MODIFIED Requirements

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

### Requirement: Tray-mode default config location

In tray mode, when no positional database path is given, the system SHALL default to `%APPDATA%\telebrain\telebrain.db` instead of a working-directory-relative database. If that database has no loadable settings (and no successful one-shot YAML import), the application SHALL enter setup mode for that database path and automatically show the native window navigated to the setup-mode app-shell URL with the Settings tool selected; it SHALL NOT invent settings rows automatically beyond schema application and optional YAML import, and it SHALL NOT exit.

#### Scenario: Default database with settings found

- **WHEN** the user runs `telebrain --tray` and `%APPDATA%\telebrain\telebrain.db` has loadable settings
- **THEN** the application loads settings from that database

#### Scenario: Default database missing settings

- **WHEN** the user runs `telebrain --tray` and `%APPDATA%\telebrain\telebrain.db` has no loadable settings
- **THEN** the application enters setup mode, a native window automatically opens navigated to the setup-mode URL with `view=settings`, the expected database path appears in the log, and the process does not exit
