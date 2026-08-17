## ADDED Requirements

### Requirement: Agent catalog selects CLI profile instead of command and args

The Agent catalog editor SHALL present a profile selector whose options are the known agent profiles (`claude-code`, `cursor`, `kiro`, `codex`). The editor SHALL NOT present command or args fields. Each row SHALL still include name, model, effort, enabled, and good_at. Collecting the form SHALL persist the selected profile. Saving SHALL write the selected profile's default command and base args into the config file so the on-disk shape remains spawnable without a UI override.

#### Scenario: Agent row has profile and no command fields

- **WHEN** the operator opens the Agent section
- **THEN** each agent row shows a profile selector
- **AND** the row does not show command or args inputs

#### Scenario: Saving a kiro-profile row writes Kiro defaults

- **GIVEN** the operator adds an agent named `crm-devops` with profile `kiro` and does not type a command
- **WHEN** the operator saves
- **THEN** the written agent entry has `profile: kiro`
- **AND** its command is `kiro-cli`
- **AND** its args include `acp`

##### Example: two kiro-profile agents

- **GIVEN** rows named `kiro` and `crm-devops` both with profile `kiro`
- **WHEN** the operator saves
- **THEN** both entries use command `kiro-cli` and args containing `acp`
- **AND** both remain distinct catalog keys
