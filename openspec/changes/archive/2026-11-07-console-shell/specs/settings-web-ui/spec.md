## MODIFIED Requirements

### Requirement: Settings page left navigation

When the Settings tool is active, the UI SHALL present exactly seven inner navigation sections in the list column of the list-detail layout in this order: Chat, Inbox Rules, Brain, Agent, Models, System, and Logs. The Chat section SHALL contain Telegram bot token, admin id, home group id, optional home thread id, and the allowlist editor. The Inbox Rules section SHALL contain the existing inbox settings. The Brain section SHALL contain brain agent, model, effort, and session reset hours. The Agent section SHALL contain the agent catalog editor and SHALL NOT contain the model catalog. The Models section SHALL contain the model catalog. The System section SHALL contain MCP host, MCP port, MCP token, database path, scheduler fields, and permissions. The Logs section SHALL show the daily log tail, refreshed every 3000 milliseconds only while that section is visible. Opening the Settings tool without a section SHALL show the Chat section. Save and Apply SHALL remain global to the configuration, SHALL be placed in the page action row directly below the top bar, SHALL NOT scroll with section content, and SHALL be shown only while the Settings tool is active.

#### Scenario: First load shows Chat section

- **WHEN** the Settings tool becomes active without a section
- **THEN** the Chat section is visible and the other six sections are not the active view

#### Scenario: Switching sections does not save

- **GIVEN** the operator has edited a field in Chat without saving
- **WHEN** the operator selects the Brain section
- **THEN** the Brain section becomes visible and the unsaved Chat edit remains in the page until Save or a full reload

#### Scenario: Models section is a distinct inner nav item

- **WHEN** the Settings tool is active
- **THEN** the inner navigation includes a Models item distinct from Agent
- **AND** selecting Models shows the model catalog
- **AND** selecting Agent does not show the model catalog

#### Scenario: Logs polling follows the section

- **GIVEN** the Logs section is visible
- **WHEN** the operator selects the Chat section
- **THEN** the page stops requesting `GET /api/logs`

#### Scenario: Save and Apply stay visible while scrolling

- **GIVEN** the System section is taller than the viewport
- **WHEN** the operator scrolls to the end of the section
- **THEN** Save and Apply remain visible
