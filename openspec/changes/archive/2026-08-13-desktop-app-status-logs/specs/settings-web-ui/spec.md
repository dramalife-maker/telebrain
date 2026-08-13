## MODIFIED Requirements

### Requirement: Built-in settings page

The system SHALL serve a single-page desktop UI from the built-in HTTP server, embedded in the binary without any frontend build step. When the full runtime is healthy, the UI and its APIs SHALL be mounted on the same axum instance as the MCP server. `GET /` and `GET /settings` SHALL return that page. Settings JSON APIs SHALL remain under `/settings/api/*`. All listeners for this UI SHALL bind to 127.0.0.1 only. Opening `/settings` SHALL show the Settings tool.

#### Scenario: Settings page available in normal mode

- **GIVEN** the application started normally with a valid config
- **WHEN** the user opens `/settings` on the configured MCP host and port in a browser
- **THEN** the settings tool loads and can call the settings API on the same origin

#### Scenario: App shell available at root

- **GIVEN** the application started normally with a valid config
- **WHEN** the user opens `/` on the configured MCP host and port
- **THEN** the same embedded page loads

#### Scenario: Settings listener never binds externally

- **WHEN** any settings listener starts (normal or setup mode)
- **THEN** it is bound to 127.0.0.1 regardless of the configured MCP host value

### Requirement: Setup mode on invalid config or port conflict

When the config file is missing or invalid, or the configured MCP port is already in use, the system SHALL start a setup-mode listener on an OS-assigned ephemeral port serving the desktop UI (Status, Logs, and Settings tools) and their APIs, without starting the full runtime (no Telegram polling, brain, or scheduler). The actual setup URL SHALL be written to the log.

#### Scenario: Port conflict enters setup mode

- **GIVEN** the configured MCP port is bound by another process
- **WHEN** the application starts
- **THEN** a setup-mode listener starts on an ephemeral 127.0.0.1 port, the URL is logged, and the full runtime does not start

#### Scenario: Invalid config enters setup mode

- **GIVEN** the config file fails to parse
- **WHEN** the application starts
- **THEN** the application enters setup mode
- **AND** the settings page shows an editable template form
- **AND** the page shows a notice that settings could not be read
- **AND** the page does not instruct the operator to edit a text file

#### Scenario: Missing config enters setup mode with an editable form

- **GIVEN** the config file does not exist
- **WHEN** the application starts
- **THEN** the application enters setup mode
- **AND** the settings page shows an editable template form
- **AND** Save is enabled

#### Scenario: Setup mode serves status and logs APIs

- **GIVEN** the application is in setup mode
- **WHEN** a same-origin client requests `GET /api/status` or `GET /api/logs`
- **THEN** the setup-mode listener responds 200 with JSON
- **AND** the full runtime does not start

#### Scenario: Normal startup unchanged

- **GIVEN** a valid config and a free MCP port
- **WHEN** the application starts
- **THEN** the full runtime starts and no setup-mode listener is created

### Requirement: Settings page left navigation

When the Settings tool is active, the UI SHALL present exactly four inner navigation sections: Chat, Brain, Agent, and System. The Chat section SHALL contain Telegram bot token, admin id, home group id, optional home thread id, and the allowlist editor. The Brain section SHALL contain brain agent, model, effort, and session reset hours. The Agent section SHALL contain the agent catalog editor. The System section SHALL contain MCP host, MCP port, MCP token, database path, scheduler fields, and permissions. Opening the Settings tool SHALL show the Chat section. Save and Apply SHALL remain global to the configuration and SHALL be shown only while the Settings tool is active.

#### Scenario: First load shows Chat section

- **WHEN** the Settings tool becomes active
- **THEN** the Chat section is visible and the other three sections are not the active view

#### Scenario: Switching sections does not save

- **GIVEN** the operator has edited a field in Chat without saving
- **WHEN** the operator selects the Brain section
- **THEN** the Brain section becomes visible and the unsaved Chat edit remains in the page until Save or a full reload

