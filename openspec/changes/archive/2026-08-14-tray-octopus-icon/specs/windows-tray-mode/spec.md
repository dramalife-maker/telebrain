## ADDED Requirements

### Requirement: Tray icon matches the application icon

In tray mode the tray icon SHALL use the application's default window icon (the same octopus asset bundled for the executable and installer). The tray icon SHALL NOT be a solid-color placeholder square.

#### Scenario: Tray shows the octopus icon

- **WHEN** the application starts in tray mode
- **THEN** the notification-area icon is the application octopus icon
- **AND** it is not a solid blue square

#### Scenario: Missing default icon fails tray setup

- **GIVEN** the application has no default window icon
- **WHEN** tray icon construction runs
- **THEN** construction fails
- **AND** the process does not fall back to a solid-color placeholder

