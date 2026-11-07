## MODIFIED Requirements

### Requirement: Coarse runtime status

The system SHALL expose `GET /api/status` on the same loopback listener as the settings API, guarded by the same same-origin check. The response SHALL be `ok` true, `mode` of `setup` or `running`, `reason` null when running or a non-empty setup-mode reason when in setup mode, `version` equal to the binary's Cargo package version, `uptime_seconds` equal to the elapsed whole seconds since the settings state's start instant for this process listener, and `settings_pending_apply` as a boolean. The control panel SHALL display the mode in the status region, the version and a human-readable form of the uptime in the runtime info label, and the setup reason on the Overview tool when present. The Overview tool SHALL NOT present separate Telegram, brain, or scheduler liveness indicators. The Overview tool SHALL NOT display the config file path.

`settings_pending_apply` SHALL become true when `PUT /settings/api/config` succeeds. It SHALL be false when the process starts. While a runtime start is in progress the flag SHALL read false from the moment the listener is ready, unless a save succeeds during that start. When that start fails after the listener is ready, the flag SHALL return to its value from before the start, and SHALL stay true if a save succeeded during the start. A rejected or failed save SHALL NOT change it. A failed apply SHALL NOT change it, including when the process stays in or enters setup mode. Settings writes through any other path SHALL NOT change it.

#### Scenario: Status is setup during setup mode

- **GIVEN** the application is in setup mode
- **WHEN** the Overview tool requests `GET /api/status`
- **THEN** `mode` is `setup`
- **AND** `reason` is a non-empty string
- **AND** `version` is the Cargo package version
- **AND** `uptime_seconds` is a non-negative integer

#### Scenario: Status is running when the full runtime is up

- **GIVEN** the full runtime has started
- **WHEN** the Overview tool requests `GET /api/status`
- **THEN** `mode` is `running`
- **AND** `reason` is null
- **AND** `version` is the Cargo package version
- **AND** `uptime_seconds` is a non-negative integer

#### Scenario: Version and uptime on the runtime label

- **WHEN** the Overview tool is visible
- **THEN** the runtime info label shows the version string from the API and a human-readable uptime derived from `uptime_seconds`
- **AND** when `mode` is `setup` and `reason` is non-empty, the Overview tool shows that reason

#### Scenario: Saving marks settings as pending apply

- **GIVEN** `settings_pending_apply` is false
- **WHEN** `PUT /settings/api/config` succeeds
- **THEN** `GET /api/status` returns `settings_pending_apply` of true

#### Scenario: Rejected save leaves the flag unchanged

- **GIVEN** `settings_pending_apply` is false
- **WHEN** `PUT /settings/api/config` returns a validation error
- **THEN** `GET /api/status` returns `settings_pending_apply` of false

#### Scenario: Successful apply clears the flag

- **GIVEN** `settings_pending_apply` is true
- **WHEN** apply succeeds and the rebuilt full runtime becomes ready
- **THEN** `GET /api/status` returns `settings_pending_apply` of false

#### Scenario: Failed rebuild keeps the flag

- **GIVEN** `settings_pending_apply` is true
- **WHEN** apply fails and the process enters setup mode
- **THEN** `GET /api/status` in setup mode returns `settings_pending_apply` of true

#### Scenario: Startup failure after the listener is ready keeps the flag

- **GIVEN** `settings_pending_apply` is true
- **AND** the saved bot token is invalid
- **WHEN** apply passes preflight and the Telegram client fails to start
- **THEN** the process enters setup mode
- **AND** `GET /api/status` returns `settings_pending_apply` of true

#### Scenario: Save during startup stays pending

- **GIVEN** a runtime start is in progress and the listener is ready
- **WHEN** `PUT /settings/api/config` succeeds
- **AND** the runtime start then succeeds
- **THEN** `GET /api/status` returns `settings_pending_apply` of true

##### Example: running snapshot

- **GIVEN** MCP is serving and Telegram polling has started and the package version is `0.2.0`
- **WHEN** `GET /api/status`
- **THEN** body includes `"ok": true`, `"mode": "running"`, `"reason": null`, `"version": "0.2.0"`, a numeric `uptime_seconds`, and a boolean `settings_pending_apply`
