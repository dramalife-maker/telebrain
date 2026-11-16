## MODIFIED Requirements

### Requirement: Setup mode on invalid config or port conflict

When the config file is missing or invalid, or the configured MCP port is already in use, the system SHALL start a setup-mode listener on an OS-assigned ephemeral port serving the desktop UI (Status, Logs, and Settings tools) and their APIs, without starting the full runtime (no Telegram polling, brain, or scheduler). The actual setup URL SHALL be written to the log. When a normal startup fails after the MCP listener has been bound and the system falls back to setup mode, the system SHALL stop the MCP server and release that MCP port before the setup-mode listener starts.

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

#### Scenario: Startup failure after binding releases the MCP port

- **GIVEN** a valid config with MCP port `P` and the MCP listener on `P` has been bound
- **WHEN** a later startup step (MCP readiness probe, chat start, chat preflight, or brain start) fails and the system falls back to setup mode
- **THEN** `P` can be bound again before the setup-mode listener starts
- **AND** applying corrected settings from setup mode does not fail with a port-in-use error for `P`
