## MODIFIED Requirements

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
