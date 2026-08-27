## MODIFIED Requirements

### Requirement: Config read and write with validation

The settings API SHALL return a renderable configuration on every successful `GET /settings/api/config`: persisted settings from SQLite with secret fields (Telegram bot token, MCP token) masked when settings rows can be loaded, or a first-run template when settings are missing or unreadable. The MCP token SHALL be masked with the same placeholder in every response — `store`, `template`, and the invalid-store fallback — regardless of whether an underlying value exists. The JSON SHALL include `ok` true, `source` (`store` or `template`), `notice` (null when `source` is `store`), and `config`. The `config` object SHALL NOT include a `database` field. Saving SHALL validate required fields, value ranges, and port availability, and SHALL write settings to SQLite only when validation passes. Writes SHALL replace `app_settings`, `chat_allowed`, and `agents` in one transaction. The system SHALL NOT create a `config.yaml.bak` file. A secret field received with the mask placeholder SHALL retain its existing value when the original store value can be read. When no original store value can be read and the MCP token field still holds the mask placeholder, the system SHALL generate a new MCP token before validating and writing, so saving never fails for a missing MCP token.

#### Scenario: Secrets masked on read

- **WHEN** the settings page requests the current config from a readable store that has a Telegram token
- **THEN** `source` is `store`
- **AND** the Telegram token field contains the mask placeholder, not the plaintext token

#### Scenario: MCP token masked on every response

- **WHEN** the settings page requests the current config, whether `source` resolves to `store`, `template`, or the invalid-store fallback
- **THEN** the `mcp.token` field contains the mask placeholder
- **AND** the plaintext MCP token, and any freshly generated value, never appear in the response

#### Scenario: Missing settings returns template

- **GIVEN** the database has no settings rows
- **WHEN** the settings page requests the current config
- **THEN** `ok` is true
- **AND** `source` is `template`
- **AND** `config` is the first-run template
- **AND** Save remains enabled on the page

#### Scenario: Unreadable settings returns template

- **GIVEN** settings rows exist but cannot be assembled into a valid config
- **WHEN** the settings page requests the current config
- **THEN** `ok` is true
- **AND** `source` is `template`
- **AND** `notice` is non-empty

#### Scenario: Save with validation failure

- **WHEN** the user saves a config whose port is already in use
- **THEN** the API responds with per-field errors naming the unavailable port and the store settings are not modified

#### Scenario: Masked secret preserved on save

- **GIVEN** the store already contains a Telegram token
- **WHEN** the user saves changes to other fields while the token field still shows the mask placeholder
- **THEN** the written settings retain the original token value

#### Scenario: MCP token generated on first save

- **GIVEN** the database has no settings rows
- **WHEN** the user saves a config whose `mcp.token` field holds the mask placeholder
- **THEN** the system generates a new MCP token before validation runs
- **AND** the written settings contain that generated, non-empty MCP token
- **AND** the save does not fail with a validation error naming `mcp.token`

#### Scenario: MCP token preserved on save regardless of submitted value

- **GIVEN** the store already contains an MCP token
- **WHEN** the user saves changes to other fields
- **THEN** the written settings retain the original MCP token value
- **AND** this holds no matter what value the request's `mcp.token` field contains

#### Scenario: Save writes store without yaml backup

- **WHEN** a save passes validation
- **THEN** settings are written to SQLite in one transaction
- **AND** no `config.yaml.bak` file is created

#### Scenario: Config JSON omits database path

- **WHEN** `GET /settings/api/config` succeeds with either `store` or `template`
- **THEN** the `config` object has no `database` field

## REMOVED Requirements

### Requirement: First-run template includes generated MCP token

**Reason**: The MCP token authenticates only the local MCP server against the agent CLI telebrain itself spawns (localhost-only `Authorization: Bearer`). No operator workflow ever needs to read or copy this value, so exposing a freshly generated plaintext token in the first-run template response was an unnecessary secret disclosure. The settings page no longer displays or accepts an MCP token field at all; token generation now happens server-side at first save (see the MODIFIED "Config read and write with validation" requirement's "MCP token generated on first save" scenario).

**Migration**: None required. No client is expected to have depended on reading a plaintext MCP token from `GET /settings/api/config`, since the value was never meant to leave the process boundary. Existing stored MCP tokens are unaffected and continue to be reused as-is.
