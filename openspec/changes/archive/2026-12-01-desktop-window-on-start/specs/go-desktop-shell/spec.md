## ADDED Requirements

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
