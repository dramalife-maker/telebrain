## ADDED Requirements

### Requirement: Settings page left navigation

The settings page SHALL present exactly four left-navigation sections: Chat, Brain, Agent, and System. The Chat section SHALL contain Telegram bot token, admin id, home group id, optional home thread id, and the allowlist editor. The Brain section SHALL contain brain agent, model, effort, and session reset hours. The Agent section SHALL contain the agent catalog editor. The System section SHALL contain MCP host, MCP port, MCP token, database path, scheduler fields, and permissions. The page SHALL open on the Chat section. Save and Apply SHALL remain global actions that submit the whole configuration, not the visible section only.

#### Scenario: First load shows Chat section

- **WHEN** the settings page finishes loading
- **THEN** the Chat section is visible and the other three sections are not the active view

#### Scenario: Switching sections does not save

- **GIVEN** the operator has edited a field in Chat without saving
- **WHEN** the operator selects the Brain section
- **THEN** the Brain section becomes visible and the unsaved Chat edit remains in the page until Save or a full reload

### Requirement: Operator-facing copy never mentions YAML

User-visible strings on the settings page and in `notice` from `GET /settings/api/config` SHALL NOT contain `yaml`, `YAML`, `config.yaml`, `config.example.yaml`, `文字編輯器`, or `__KEEP__`. A Telegram token that already has a stored value SHALL be presented as already set (masked), without exposing the mask placeholder as instructional copy. The settings page SHALL NOT display the config file path. The settings page SHALL NOT tell the operator to open or copy a text file.

#### Scenario: Missing-config notice has no file-format words

- **GIVEN** the config file does not exist
- **WHEN** the settings page loads
- **THEN** the notice tells the operator to fill in settings and save
- **AND** the notice does not mention YAML, a config filename, or a text editor

#### Scenario: Unreadable-config notice has no file-format words

- **GIVEN** the config file exists but cannot be parsed
- **WHEN** the settings page loads
- **THEN** the notice tells the operator that settings could not be read and that saving will create new settings
- **AND** the notice does not mention YAML, a config filename, or a text editor

### Requirement: Allowlist and agent rows can be added and removed

The Chat allowlist and the Agent catalog SHALL be edited as lists of rows. The operator SHALL be able to add a row and remove a row without typing map keys in a nested object. When the allowlist is empty, the Chat section SHALL still show one blank allowlist row. Collecting the form SHALL omit allowlist rows whose chat id and user ids are both empty.

#### Scenario: Add an allowlist row

- **GIVEN** the Chat section shows one allowlist row
- **WHEN** the operator adds a row and fills a new chat id and user ids
- **THEN** saving includes both allowlist entries

#### Scenario: Blank allowlist row omitted

- **GIVEN** one filled allowlist row and one completely empty allowlist row
- **WHEN** the operator saves
- **THEN** the written config contains only the filled allowlist entry

### Requirement: First-run template includes generated MCP token

When `GET /settings/api/config` returns `source` `template`, the config object SHALL include an empty Telegram bot token, empty allowlist, `mcp.port` 8765, a non-empty generated MCP token, `brain.agent` `claude-code`, and an enabled `claude-code` agent. The template SHALL NOT be validated as a complete runnable config before the operator saves.

#### Scenario: Template is fillable but not yet valid

- **GIVEN** the config file does not exist
- **WHEN** the settings page requests the current config
- **THEN** `source` is `template`
- **AND** `chat.token` is an empty string
- **AND** `mcp.token` is a non-empty string
- **AND** `mcp.port` is 8765
- **AND** `agents` contains `claude-code`

##### Example: missing file GET body

- **GIVEN** no file at the configured config path
- **WHEN** `GET /settings/api/config`
- **THEN** `ok` is true, `source` is `"template"`, `config.chat.token` is `""`, `config.mcp.port` is `8765`, and `config.mcp.token` has length at least 8

## MODIFIED Requirements

### Requirement: Setup mode on invalid config or port conflict

When the config file is missing or invalid, or the configured MCP port is already in use, the system SHALL start a setup-mode listener on an OS-assigned ephemeral port serving only the settings page and API, without starting the full runtime (no Telegram polling, brain, or scheduler). The actual setup URL SHALL be written to the log, and in tray mode SHALL also be shown in a dialog.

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

#### Scenario: Normal startup unchanged

- **GIVEN** a valid config and a free MCP port
- **WHEN** the application starts
- **THEN** the full runtime starts and no setup-mode listener is created

### Requirement: Config read and write with validation

The settings API SHALL return a renderable configuration on every successful `GET /settings/api/config`: the loaded file with secret fields (Telegram bot token) masked when the file can be read, or a first-run template when the file is missing or unreadable. The JSON SHALL include `ok` true, `source` (`file` or `template`), `notice` (null when `source` is `file`), and `config`. Saving SHALL validate required fields, value ranges, and port availability, and SHALL write back to the config file only when validation passes. When a previous file exists, saving SHALL copy it to `config.yaml.bak` first. When no previous file exists, saving SHALL create the file without a backup. A secret field received with the mask placeholder SHALL retain its existing value when the original file can be read.

#### Scenario: Secrets masked on read

- **WHEN** the settings page requests the current config from a readable file that has a Telegram token
- **THEN** `source` is `file`
- **AND** the Telegram token field contains the mask placeholder, not the plaintext token

#### Scenario: Missing file returns template

- **GIVEN** the config file does not exist
- **WHEN** the settings page requests the current config
- **THEN** `ok` is true
- **AND** `source` is `template`
- **AND** `config` is the first-run template
- **AND** Save remains enabled on the page

#### Scenario: Unreadable file returns template

- **GIVEN** the config file exists but cannot be parsed
- **WHEN** the settings page requests the current config
- **THEN** `ok` is true
- **AND** `source` is `template`
- **AND** `notice` is non-empty

#### Scenario: Save with validation failure

- **WHEN** the user saves a config whose port is already in use
- **THEN** the API responds with per-field errors naming the unavailable port and the config file is not modified

#### Scenario: Masked secret preserved on save

- **GIVEN** the config already contains a Telegram token
- **WHEN** the user saves changes to other fields while the token field still shows the mask placeholder
- **THEN** the written config retains the original token value

#### Scenario: Backup created before write

- **WHEN** a save passes validation and a previous config file exists
- **THEN** the previous config file is copied to `config.yaml.bak` before the new content is written

#### Scenario: First save creates the file without backup

- **GIVEN** the config file does not exist
- **WHEN** a save passes validation
- **THEN** the config file is created
- **AND** no `.bak` file is created

