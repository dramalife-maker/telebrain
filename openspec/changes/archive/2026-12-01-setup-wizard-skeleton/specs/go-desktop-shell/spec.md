## ADDED Requirements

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
