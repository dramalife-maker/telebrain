## MODIFIED Requirements

### Requirement: Coarse runtime status

The system SHALL expose `GET /api/status` on the same loopback listener as the settings API, guarded by the same same-origin check. The response SHALL be `ok` true, `mode` of `setup` or `running`, `reason` null when running or a non-empty setup-mode reason when in setup mode, `version` equal to the binary's Cargo package version, and `uptime_seconds` equal to the elapsed whole seconds since the settings state's start instant for this process listener. The Status tool SHALL display the mode, the version, a human-readable form of the uptime, and the setup reason when present. The Status tool SHALL NOT present separate Telegram, brain, or scheduler liveness indicators. The Status tool SHALL NOT display the config file path.

#### Scenario: Status is setup during setup mode

- **GIVEN** the application is in setup mode
- **WHEN** the Status tool requests `GET /api/status`
- **THEN** `mode` is `setup`
- **AND** `reason` is a non-empty string
- **AND** `version` is the Cargo package version
- **AND** `uptime_seconds` is a non-negative integer

#### Scenario: Status is running when the full runtime is up

- **GIVEN** the full runtime has started
- **WHEN** the Status tool requests `GET /api/status`
- **THEN** `mode` is `running`
- **AND** `reason` is null
- **AND** `version` is the Cargo package version
- **AND** `uptime_seconds` is a non-negative integer

#### Scenario: Status page shows version and uptime

- **WHEN** the Status tool is visible
- **THEN** the page shows the version string from the API
- **AND** the page shows a human-readable uptime derived from `uptime_seconds`
- **AND** when `mode` is `setup` and `reason` is non-empty, the page shows that reason under a cause label

##### Example: running snapshot

- **GIVEN** MCP is serving and Telegram polling has started and the package version is `0.2.0`
- **WHEN** `GET /api/status`
- **THEN** body includes `"ok": true`, `"mode": "running"`, `"reason": null`, `"version": "0.2.0"`, and a numeric `uptime_seconds`

