## MODIFIED Requirements

### Requirement: App-level tools

The desktop UI SHALL present exactly five top-level tools in a left navigation, in this order: Overview, Calendar, Schedule, Data, and Settings. The Data tool SHALL contain the Memory, Project and Session sections; references to the Memory, Project or Session tool in other requirements refer to those sections. The Settings tool SHALL contain the existing settings sections (including Chat, Inbox Rules, Brain, Agent, Models, System, and Logs, and any first-run simple form). Save and Apply SHALL appear only while the Settings tool is active and SHALL still submit the whole configuration. The Overview, Calendar, Schedule, and Data tools SHALL NOT show Save or Apply.

#### Scenario: Default tool from query

- **WHEN** the operator opens `/?view=overview`
- **THEN** the Overview tool is the active view

#### Scenario: Calendar tool from query

- **WHEN** the operator opens `/?view=calendar`
- **THEN** the Calendar tool is the active view

#### Scenario: Data tool from query

- **WHEN** the operator opens `/?view=data&section=project`
- **THEN** the Data tool is the active view
- **AND** the Project section is visible

#### Scenario: Settings tool keeps inner sections

- **GIVEN** the Settings tool is active
- **WHEN** the operator selects the Brain section
- **THEN** the Brain settings section is visible
- **AND** the top-level tool remains Settings

#### Scenario: Switching top-level tools does not save

- **GIVEN** the operator has edited a settings field without saving
- **WHEN** the operator selects the Overview tool
- **THEN** the Overview tool is visible
- **AND** the unsaved settings edit remains until Save or a full reload
