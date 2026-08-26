## MODIFIED Requirements

### Requirement: Config read and write with validation

The settings API SHALL return a renderable configuration on every successful `GET /settings/api/config`: persisted settings from SQLite with secret fields (Telegram bot token) masked when settings rows can be loaded, or a first-run template when settings are missing or unreadable. The JSON SHALL include `ok` true, `source` (`store` or `template`), `notice` (null when `source` is `store`), and `config`. The `config` object SHALL NOT include a `database` field. Saving SHALL validate required fields, value ranges, and port availability, and SHALL write settings to SQLite only when validation passes. Writes SHALL replace `app_settings`, `chat_allowed`, and `agents` in one transaction. The system SHALL NOT create a `config.yaml.bak` file. A secret field received with the mask placeholder SHALL retain its existing value when the original store value can be read.

#### Scenario: Secrets masked on read

- **WHEN** the settings page requests the current config from a readable store that has a Telegram token
- **THEN** `source` is `store`
- **AND** the Telegram token field contains the mask placeholder, not the plaintext token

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

#### Scenario: Save writes store without yaml backup

- **WHEN** a save passes validation
- **THEN** settings are written to SQLite in one transaction
- **AND** no `config.yaml.bak` file is created

#### Scenario: Config JSON omits database path

- **WHEN** `GET /settings/api/config` succeeds with either `store` or `template`
- **THEN** the `config` object has no `database` field

### Requirement: Operator-facing copy never mentions YAML

User-visible strings on the settings page and in `notice` from `GET /settings/api/config` SHALL NOT contain `yaml`, `YAML`, `config.yaml`, `config.example.yaml`, `文字編輯器`, or `__KEEP__`. A Telegram token that already has a stored value SHALL be presented as already set (masked), without exposing the mask placeholder as instructional copy. The settings page SHALL NOT display the database file path. The settings page SHALL NOT tell the operator to open or copy a text file.

#### Scenario: Missing-settings notice has no file-format words

- **GIVEN** the database has no settings rows
- **WHEN** the settings page loads
- **THEN** the notice tells the operator to fill in settings and save
- **AND** the notice does not mention YAML, a config filename, or a text editor

#### Scenario: Unreadable-settings notice has no file-format words

- **GIVEN** settings rows exist but cannot be assembled into a valid config
- **WHEN** the settings page loads
- **THEN** the notice tells the operator that settings could not be read and that saving will create new settings
- **AND** the notice does not mention YAML, a config filename, or a text editor

### Requirement: First-run template includes generated MCP token

When `GET /settings/api/config` returns `source` `template`, the config object SHALL include an empty Telegram bot token, empty allowlist, `mcp.port` 8765, a non-empty generated MCP token, `brain.agent` `claude-code`, and an enabled `claude-code` agent. The template SHALL NOT be validated as a complete runnable config before the operator saves. The template object SHALL NOT include a `database` field.

#### Scenario: Template is fillable but not yet valid

- **GIVEN** the database has no settings rows
- **WHEN** the settings page requests the current config
- **THEN** `source` is `template`
- **AND** `chat.token` is an empty string
- **AND** `mcp.token` is a non-empty string
- **AND** `mcp.port` is 8765
- **AND** `agents` contains `claude-code`

##### Example: missing settings GET body

- **GIVEN** no settings rows in the database
- **WHEN** `GET /settings/api/config`
- **THEN** `ok` is true, `source` is `"template"`, `config.chat.token` is `""`, `config.mcp.port` is `8765`, and `config.mcp.token` has length at least 8

### Requirement: First-run simple setup form

When `GET /settings/api/config` returns `source` `template`, the Settings tool SHALL default to a simple setup form that shows only the Telegram bot token, admin id, and home group id fields, plus Save, Apply, and a control to open advanced settings. The simple form SHALL NOT require the operator to edit the allowlist, brain, agents, or system sections. Saving from the simple form SHALL submit a full configuration that includes the template defaults for unspecified fields and an `allowed` map containing exactly one entry whose key is the home group id and whose `user_ids` contain the admin id with `require_mention` false.

#### Scenario: Template opens simple form

- **GIVEN** the database has no settings rows
- **WHEN** the Settings tool loads
- **THEN** the simple setup form is shown
- **AND** the four-section advanced navigation is not the default view

#### Scenario: Simple save synthesizes allowlist

- **GIVEN** the simple setup form with bot token `t`, admin id `1`, and group id `-100`
- **WHEN** the operator saves
- **THEN** the written settings have `chat.token` `t`, `chat.admin_id` `1`, `chat.group_id` `-100`
- **AND** `chat.allowed` contains key `-100` with `user_ids` including `1`

##### Example: synthesized allowed

- **GIVEN** admin id `42` and group id `-100123`
- **WHEN** simple save runs
- **THEN** `chat.allowed` is `{ "-100123": { "user_ids": [42], "require_mention": false } }`

#### Scenario: Advanced settings available

- **GIVEN** the simple setup form is visible
- **WHEN** the operator chooses advanced settings
- **THEN** the existing four-section settings form is shown

### Requirement: Existing config keeps full settings form

When `GET /settings/api/config` returns `source` `store`, the Settings tool SHALL show the existing four-section settings form and SHALL NOT open in the simple first-run form.

#### Scenario: Store source uses full form

- **GIVEN** readable settings rows in the database
- **WHEN** the Settings tool loads
- **THEN** the Chat, Brain, Agent, and System sections are available
- **AND** the simple-only three-field layout is not the default
