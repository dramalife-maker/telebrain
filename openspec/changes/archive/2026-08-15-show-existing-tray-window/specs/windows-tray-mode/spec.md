## MODIFIED Requirements

### Requirement: Close button hides the window to the tray

In tray mode, when the operator closes the native desktop window via the title-bar close button, the system SHALL hide that window and SHALL NOT exit the process. The tray icon SHALL remain. Telegram polling, the brain session, and the scheduler SHALL continue if they were running. The operator SHALL be able to show that same window again via the tray open-window action and via a left-click on the tray icon. Re-showing SHALL reuse the existing window (including a hidden one): the system SHALL show it, give it input focus, and navigate it to the current shared app-shell URL when that URL differs from the window's current location. The system SHALL NOT destroy the existing window in order to create another window with the same label. The system SHALL NOT report a failure to create a settings window because a window with that label already exists. Only the tray exit item SHALL perform graceful shutdown and terminate the process.

#### Scenario: Title-bar close hides the window

- **GIVEN** the desktop window is visible and the full runtime is running
- **WHEN** the operator clicks the title-bar close button
- **THEN** the window is no longer visible
- **AND** the tray icon remains
- **AND** the process does not exit

#### Scenario: Window can be opened again after close

- **GIVEN** the operator has closed the desktop window with the title-bar close button
- **WHEN** the operator selects the tray open-window item
- **THEN** the same native window becomes visible
- **AND** it is navigated to the current shared app-shell URL when that URL differs from the window's current location
- **AND** it takes focus
- **AND** the process is still the same running instance
- **AND** the system does not create a second window with the settings label

#### Scenario: Left click re-shows the hidden window

- **GIVEN** the operator has closed the desktop window with the title-bar close button
- **WHEN** the operator left-clicks the tray icon
- **THEN** the same native window becomes visible and takes focus
- **AND** the system does not report that creating the settings window failed because the label already exists

#### Scenario: Open-window while the window is already visible

- **GIVEN** the desktop window is already visible
- **WHEN** the operator selects the tray open-window item or left-clicks the tray icon
- **THEN** the existing window takes focus
- **AND** the system does not create a second window with the settings label

#### Scenario: Tray exit still terminates

- **GIVEN** the desktop window was hidden with the title-bar close button
- **WHEN** the operator selects the tray exit item
- **THEN** the application completes its existing shutdown sequence and the process exits
