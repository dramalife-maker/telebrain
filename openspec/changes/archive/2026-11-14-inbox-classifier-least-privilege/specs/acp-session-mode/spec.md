## MODIFIED Requirements

### Requirement: Call sites open sessions with fixed SessionMode defaults

When opening an ACP session, the system SHALL set `OpenSessionOptions.mode` as follows: resident brain open and rebuild paths SHALL use `Auto`; scheduler agent runs SHALL use `Bypass`; followup due-agent runs SHALL use `Bypass`; inbox classifier short-lived sessions SHALL use `Auto`; schedule draft short-lived sessions SHALL use `Auto`. Inbox classifier and schedule draft sessions SHALL deny every permission request, SHALL attach no MCP servers, and SHALL use as working directory a new empty temporary directory that is removed when the session ends, including on error, timeout and cancellation. The system SHALL NOT expose settings UI, config fields, or chat commands in this change to override those defaults.

#### Scenario: Brain opens with Auto

- **WHEN** the resident brain opens or rebuilds a daily conversation ACP session
- **THEN** `OpenSessionOptions.mode` is `Auto`

#### Scenario: Unattended task paths open with Bypass

- **WHEN** a scheduler agent run or a due followup agent run is opened
- **THEN** `OpenSessionOptions.mode` is `Bypass`

#### Scenario: Text-only sessions are restricted

- **WHEN** an inbox classifier or schedule draft session is opened
- **THEN** `OpenSessionOptions.mode` is `Auto`, `mcp_servers` is empty and `cwd` is an empty temporary directory
- **AND** after the session ends that directory no longer exists

##### Example: call-site defaults

| Call site | SessionMode | Working directory |
| --------- | ----------- | ----------------- |
| Brain daily session | `Auto` | unchanged |
| Scheduler agent | `Bypass` | unchanged |
| Followup due agent | `Bypass` | unchanged |
| Inbox classifier | `Auto` | new empty temporary directory |
| Schedule draft | `Auto` | new empty temporary directory |
