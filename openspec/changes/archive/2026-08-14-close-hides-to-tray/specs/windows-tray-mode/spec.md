## ADDED Requirements

### Requirement: Close button hides the window to the tray

In tray mode, when the operator closes the native desktop window via the title-bar close button, the system SHALL hide that window and SHALL NOT exit the process. The tray icon SHALL remain. Telegram polling, the brain session, and the scheduler SHALL continue if they were running. The operator SHALL be able to show the window again via the tray open-window action (and via a left-click on the tray icon once that action exists). Only the tray exit item SHALL perform graceful shutdown and terminate the process.

#### Scenario: Title-bar close hides the window

- **GIVEN** the desktop window is visible and the full runtime is running
- **WHEN** the operator clicks the title-bar close button
- **THEN** the window is no longer visible
- **AND** the tray icon remains
- **AND** the process does not exit

#### Scenario: Window can be opened again after close

- **GIVEN** the operator has closed the desktop window with the title-bar close button
- **WHEN** the operator selects the tray open-window item
- **THEN** a native window opens navigated to the current shared app-shell URL and takes focus
- **AND** the process is still the same running instance

#### Scenario: Tray exit still terminates

- **GIVEN** the desktop window was hidden with the title-bar close button
- **WHEN** the operator selects the tray exit item
- **THEN** the application completes its existing shutdown sequence and the process exits

