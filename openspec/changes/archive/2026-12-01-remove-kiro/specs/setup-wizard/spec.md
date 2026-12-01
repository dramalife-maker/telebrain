## MODIFIED Requirements

### Requirement: Brain profile detection API

The system SHALL expose `GET /settings/api/setup/agents` under the same same-origin check as the settings API, in both setup mode and running mode. The response SHALL list the profiles `claude-code`, `cursor`, `agy` and `codex`, each with its default command, whether that command is found on PATH, and whether the profile supports untrusted inbox content (false for `cursor` and `agy`). Detection SHALL NOT start the command.

#### Scenario: Installed and missing profiles

- **GIVEN** `claude-agent-acp` is on PATH and `agy` is not
- **WHEN** the console requests `GET /settings/api/setup/agents`
- **THEN** `claude-code` is reported installed with inbox support true
- **AND** `agy` is reported not installed with inbox support false

### Requirement: AI Provider settings section

The settings page SHALL present the installed AI tools as an "AI Provider" section with one tab per provider (`claude-code`, `cursor`, `agy`, `codex`). Each tab SHALL show the provider's installed state from `GET /settings/api/setup/agents`, a re-check control that runs the handshake, its installation instructions only while it is not installed, its login instructions (collapsed when it is installed), its limitations on untrusted inbox content (`cursor`, `agy` and `codex`), its model catalog with the behavior of "Model catalog view in Models section", and a control that creates an agent using this provider. The section SHALL be reachable directly from the settings navigation and SHALL replace the separate Models section; stored data and APIs SHALL be unchanged.

#### Scenario: Provider tab shows status and models

- **WHEN** the operator opens the AI Provider section and the `cursor` tab
- **THEN** the tab shows whether cursor is installed, a re-check control, its instructions and its cached models

#### Scenario: Installed provider hides installation steps

- **GIVEN** `claude-code` is installed
- **WHEN** the operator opens its tab
- **THEN** no installation steps are shown and the login instructions are available collapsed
