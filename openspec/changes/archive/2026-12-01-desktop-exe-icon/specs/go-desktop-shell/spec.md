## ADDED Requirements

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
