## MODIFIED Requirements

### Requirement: Model fields use the cached profile list

The Brain model field and each Agent catalog row's model field SHALL present a selector populated from `GET /api/models` for the relevant profile (brain uses the selected brain agent's profile; an agent row uses that row's profile). The selector SHALL only include models where `enabled` is true. If the current saved value is not among the enabled options, the selector SHALL still show that value so saving does not drop it. The operator SHALL be able to save a model id that is not in the list. When the models API is unavailable, the fields SHALL fall back to a text input.

#### Scenario: Agent row model options follow profile

- **GIVEN** `/api/models?profile=kiro` returns ids `claude-haiku-4.5` and `auto`, both `enabled` true
- **WHEN** the operator sets an agent row profile to `kiro`
- **THEN** that row's model selector includes those ids and an empty default option

#### Scenario: Unknown saved model is kept

- **GIVEN** an agent row has model `my-custom-id` which is not in the cached list
- **WHEN** the Agent section renders that row
- **THEN** the model selector includes `my-custom-id`

#### Scenario: Disabled model excluded unless currently selected

- **GIVEN** `/api/models?profile=kiro` returns `claude-haiku-4.5` (`enabled` true) and `legacy-model` (`enabled` false)
- **WHEN** an agent row with profile `kiro` and no saved model renders
- **THEN** the selector includes `claude-haiku-4.5` and does not include `legacy-model`

#### Scenario: Disabled model kept when it is the saved value

- **GIVEN** `/api/models?profile=kiro` returns `legacy-model` with `enabled` false
- **AND** an agent row's saved model is `legacy-model`
- **WHEN** the Agent section renders that row
- **THEN** the selector includes `legacy-model` as a selectable option

## ADDED Requirements

### Requirement: Model catalog view in Agent section

The Agent section SHALL show a model catalog block above the agent list, with one card per known profile (`claude-code`, `cursor`, `kiro`, `codex`). The `claude-code` card SHALL have no refresh control and SHALL load its cached list automatically (`GET /api/models?profile=claude-code`, no `refresh`) whenever the Agent section becomes active. Each of the `cursor`, `kiro`, and `codex` cards SHALL have a refresh control that requests `GET /api/models?profile=<name>&refresh=1`; these three cards SHALL start empty and SHALL NOT fetch until the operator activates the refresh control. While a refresh request is in flight, the triggering control SHALL be disabled and SHALL show a loading state. A card's list SHALL render each model as a row with model id, label, source (`seed` or `cli`), and an enabled checkbox; disabled models SHALL remain visible in the list, styled to indicate they are disabled, not hidden. Toggling a row's checkbox SHALL call `PUT /api/models/toggle` for that row's `(profile, model_id)`; on failure the checkbox SHALL revert to its prior state and an error SHALL be shown. When a refresh request fails, the card SHALL keep showing its previous list content and SHALL display the error text instead of clearing the list.

#### Scenario: Opening Agent section loads Claude Code list automatically

- **WHEN** the operator opens the Agent section
- **THEN** the `claude-code` card's model list is populated without the operator clicking anything

#### Scenario: CLI-backed card starts empty

- **WHEN** the operator opens the Agent section
- **THEN** the `cursor`, `kiro`, and `codex` cards show an empty/not-yet-loaded state
- **AND** no `refresh=1` request has been made for those profiles

#### Scenario: Refresh button shows loading state

- **WHEN** the operator clicks the `kiro` card's refresh control
- **THEN** that control is disabled and shows a loading indication until the request completes

#### Scenario: Failed refresh keeps the previous list

- **GIVEN** the `kiro` card already shows a list from a prior successful refresh
- **WHEN** the operator clicks refresh again and the request fails
- **THEN** the card still shows the previously loaded list
- **AND** an error message from the response is shown

#### Scenario: Disabled model stays visible in the catalog list

- **GIVEN** the `kiro` card shows a model row with `enabled` false
- **WHEN** the card's list renders
- **THEN** that row is still shown, visually marked as disabled

#### Scenario: Toggling a checkbox updates enabled state

- **WHEN** the operator unchecks a model row's enabled checkbox
- **THEN** the page sends `PUT /api/models/toggle` with that row's profile, model id, and `enabled: false`

#### Scenario: Failed toggle reverts the checkbox

- **WHEN** the operator toggles a checkbox and the toggle request fails
- **THEN** the checkbox reverts to its state before the click
- **AND** an error is shown
