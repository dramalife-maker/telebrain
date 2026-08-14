## ADDED Requirements

### Requirement: First-run simple setup form

When `GET /settings/api/config` returns `source` `template`, the Settings tool SHALL default to a simple setup form that shows only the Telegram bot token, admin id, and home group id fields, plus Save, Apply, and an control to open advanced settings. The simple form SHALL NOT require the operator to edit the allowlist, brain, agents, or system sections. Saving from the simple form SHALL submit a full configuration that includes the template defaults for unspecified fields and an `allowed` map containing exactly one entry whose key is the home group id and whose `user_ids` contain the admin id with `require_mention` false.

#### Scenario: Template opens simple form

- **GIVEN** the config file does not exist
- **WHEN** the Settings tool loads
- **THEN** the simple setup form is shown
- **AND** the four-section advanced navigation is not the default view

#### Scenario: Simple save synthesizes allowlist

- **GIVEN** the simple setup form with bot token `t`, admin id `1`, and group id `-100`
- **WHEN** the operator saves
- **THEN** the written config has `chat.token` `t`, `chat.admin_id` `1`, `chat.group_id` `-100`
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

When `GET /settings/api/config` returns `source` `file`, the Settings tool SHALL show the existing four-section settings form and SHALL NOT open in the simple first-run form.

#### Scenario: File source uses full form

- **GIVEN** a readable config file
- **WHEN** the Settings tool loads
- **THEN** the Chat, Brain, Agent, and System sections are available
- **AND** the simple-only three-field layout is not the default

