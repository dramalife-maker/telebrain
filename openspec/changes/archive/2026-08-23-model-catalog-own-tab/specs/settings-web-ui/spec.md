## MODIFIED Requirements

### Requirement: Settings page left navigation

When the Settings tool is active, the UI SHALL present exactly five inner navigation sections: Chat, Brain, Agent, Models, and System. The Chat section SHALL contain Telegram bot token, admin id, home group id, optional home thread id, and the allowlist editor. The Brain section SHALL contain brain agent, model, effort, and session reset hours. The Agent section SHALL contain the agent catalog editor and SHALL NOT contain the model catalog. The Models section SHALL contain the model catalog. The System section SHALL contain MCP host, MCP port, MCP token, database path, scheduler fields, and permissions. Opening the Settings tool SHALL show the Chat section. Save and Apply SHALL remain global to the configuration and SHALL be shown only while the Settings tool is active.

#### Scenario: First load shows Chat section

- **WHEN** the Settings tool becomes active
- **THEN** the Chat section is visible and the other four sections are not the active view

#### Scenario: Switching sections does not save

- **GIVEN** the operator has edited a field in Chat without saving
- **WHEN** the operator selects the Brain section
- **THEN** the Brain section becomes visible and the unsaved Chat edit remains in the page until Save or a full reload

#### Scenario: Models section is a distinct inner nav item

- **WHEN** the Settings tool is active
- **THEN** the inner navigation includes a Models item distinct from Agent
- **AND** selecting Models shows the model catalog
- **AND** selecting Agent does not show the model catalog

## REMOVED Requirements

### Requirement: Model catalog view in Agent section

**Reason**: The catalog is too long to share the Agent section with the agent list editor.

**Migration**: Use the Models inner section. Catalog cards, refresh, and enable checkboxes keep the same API.

#### Scenario: Agent section no longer hosts the catalog

- **WHEN** the operator opens the Agent section
- **THEN** the model catalog is not shown in that section

## ADDED Requirements

### Requirement: Model catalog view in Models section

The Models section SHALL show a model catalog block with one card per known profile (`claude-code`, `cursor`, `kiro`, `codex`). The `claude-code` card SHALL have no refresh control and SHALL load its cached list automatically (`GET /api/models?profile=claude-code`, no `refresh`) whenever the Models section becomes active. Each of the `cursor`, `kiro`, and `codex` cards SHALL have a refresh control that requests `GET /api/models?profile=<name>&refresh=1`; these three cards SHALL start empty and SHALL NOT fetch until the operator activates the refresh control. While a refresh request is in flight, the triggering control SHALL be disabled and SHALL show a loading state. A card's list SHALL render each model as a row with model id, label, source (`seed` or `cli`), and an enabled checkbox; disabled models SHALL remain visible in the list, styled to indicate they are disabled, not hidden. Toggling a row's checkbox SHALL call `PUT /api/models/toggle` for that row's `(profile, model_id)`; on failure the checkbox SHALL revert to its prior state and an error SHALL be shown. When a refresh request fails, the card SHALL keep showing its previous list content and SHALL display the error text instead of clearing the list.

#### Scenario: Opening Models section loads Claude Code list automatically

- **WHEN** the operator opens the Models section
- **THEN** the `claude-code` card's model list is populated without the operator clicking anything

#### Scenario: CLI-backed card starts empty

- **WHEN** the operator opens the Models section
- **THEN** the `cursor`, `kiro`, and `codex` cards show an empty/not-yet-loaded state
- **AND** no `refresh=1` request has been made for those profiles

#### Scenario: Opening Agent section does not show the catalog

- **WHEN** the operator opens the Agent section
- **THEN** the model catalog is not visible in that section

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
