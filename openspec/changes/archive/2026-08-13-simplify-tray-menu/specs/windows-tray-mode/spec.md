## MODIFIED Requirements

### Requirement: Tray menu

In tray mode the system SHALL display a tray icon with a menu containing exactly these items: open window, a checkable auto-start-on-login item, and exit. The menu SHALL NOT contain items that open the config file or the log directory. The open-window item SHALL open a native window navigated to the current app-shell URL and give it input focus. A left-button click on the tray icon SHALL perform the same open-window action. The menu SHALL appear on right-click and SHALL NOT appear on left-click.

#### Scenario: Open window from tray menu while running

- **WHEN** the user selects the open-window menu item while the application is running normally with a valid config
- **THEN** a native window opens navigated to `http://127.0.0.1:<port>/?view=status` using the currently configured MCP port, and the window takes focus

#### Scenario: Left click opens the window

- **WHEN** the user left-clicks the tray icon while a shared URL is available
- **THEN** a native window opens navigated to that URL and takes focus
- **AND** the tray menu is not shown

#### Scenario: Right click shows the reduced menu

- **WHEN** the user right-clicks the tray icon
- **THEN** the menu contains open window, auto-start, and exit
- **AND** the menu does not contain open-config or open-log-directory items

#### Scenario: Menu has no config or log-folder items

- **WHEN** the tray menu is shown
- **THEN** no item opens the config file in an external editor
- **AND** no item opens the log directory in Explorer

