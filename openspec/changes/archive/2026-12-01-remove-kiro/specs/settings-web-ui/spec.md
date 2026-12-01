## MODIFIED Requirements

### Requirement: Agent catalog selects CLI profile instead of command and args

The Agent catalog editor SHALL present an AI Provider selector whose options are the configured providers, shown by display name and stored as the provider id. The editor SHALL NOT present command, args or environment fields; those belong to the provider. Each row SHALL still include name, model, effort, enabled, and good_at. Collecting the form SHALL persist the selected provider id.

#### Scenario: Agent row has a provider and no command fields

- **WHEN** the operator opens the Agent section
- **THEN** each agent row shows an AI Provider selector
- **AND** the row does not show command, args or environment inputs

#### Scenario: Two agents share a provider

- **GIVEN** rows named `cursor` and `crm-devops` both choosing the `Cursor` provider
- **WHEN** the operator saves
- **THEN** both agents store that provider's id and remain distinct catalog keys

### Requirement: Model fields use the cached profile list

The Brain model field and each Agent catalog row's model field SHALL present a selector populated from `GET /api/models` for the relevant profile (brain uses the selected brain agent's profile; an agent row uses that row's profile). The selector SHALL only include models where `enabled` is true. If the current saved value is not among the enabled options, the selector SHALL still show that value so saving does not drop it. The operator SHALL be able to save a model id that is not in the list. When the models API is unavailable, the fields SHALL fall back to a text input.

#### Scenario: Agent row model options follow profile

- **GIVEN** `/api/models?profile=cursor` returns ids `claude-haiku-4.5` and `auto`, both `enabled` true
- **WHEN** the operator sets an agent row profile to `cursor`
- **THEN** that row's model selector includes those ids and an empty default option

#### Scenario: Unknown saved model is kept

- **GIVEN** an agent row has model `my-custom-id` which is not in the cached list
- **WHEN** the Agent section renders that row
- **THEN** the model selector includes `my-custom-id`

#### Scenario: Disabled model excluded unless currently selected

- **GIVEN** `/api/models?profile=cursor` returns `claude-haiku-4.5` (`enabled` true) and `legacy-model` (`enabled` false)
- **WHEN** an agent row with profile `cursor` and no saved model renders
- **THEN** the selector includes `claude-haiku-4.5` and does not include `legacy-model`

#### Scenario: Disabled model kept when it is the saved value

- **GIVEN** `/api/models?profile=cursor` returns `legacy-model` with `enabled` false
- **AND** an agent row's saved model is `legacy-model`
- **WHEN** the Agent section renders that row
- **THEN** the selector includes `legacy-model` as a selectable option

### Requirement: Model catalog view in Models section

The Models section SHALL show one tab per known profile (`claude-code`, `cursor`, `codex`, `agy`), each labelled with its enabled count once loaded. The `claude-code` tab SHALL load its cached list automatically (`GET /api/models?profile=claude-code`, no `refresh`) whenever the Models section becomes active. Every other profile SHALL load its cached list automatically (`GET /api/models?profile=<name>`, no `refresh`) the first time its tab is shown, and SHALL request `refresh=1` only when the operator activates its refresh control. While a refresh request is in flight, the refresh control SHALL be disabled and SHALL show a loading state. Each tab SHALL offer a search field, a show-all toggle and a summary of enabled and total models. By default the list SHALL show enabled models only; with show-all on or a non-empty search it SHALL show every matching model, marking disabled ones as disabled. Toggling a model's checkbox SHALL call `PUT /api/models/toggle` for that `(profile, model_id)`; on success the row SHALL briefly show `已生效`, and on failure the checkbox SHALL revert to its prior state and an error SHALL be shown. When a refresh request fails, the tab SHALL keep showing its previous list and SHALL display the error text.

#### Scenario: Opening Models section loads Claude Code list automatically

- **WHEN** the operator opens the Models section
- **THEN** the `claude-code` tab's model list is populated without the operator clicking anything

#### Scenario: CLI-backed profile shows its cached list

- **GIVEN** the `cursor` profile has stored models
- **WHEN** the operator opens the `cursor` tab
- **THEN** the tab shows the stored models without the operator clicking refresh
- **AND** no `refresh=1` request has been made for `cursor`

#### Scenario: Opening Agent section does not show the catalog

- **WHEN** the operator opens the Agent section
- **THEN** the model catalog is not visible in that section

#### Scenario: Refresh button shows loading state

- **WHEN** the operator activates the `cursor` refresh control
- **THEN** that control is disabled and shows a loading indication until the request completes
