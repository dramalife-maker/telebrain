## MODIFIED Requirements

### Requirement: App-level tools

The desktop UI SHALL present exactly eight top-level tools in a left navigation: Status, Logs, Memory, Project, Session, Schedule, Template, and Settings. The Settings tool SHALL contain the existing settings sections (including Chat, Brain, Agent, Models, and System, and any first-run simple form). Save and Apply SHALL appear only while the Settings tool is active and SHALL still submit the whole configuration. The Status, Logs, Memory, Project, Session, Schedule, and Template tools SHALL NOT show Save or Apply.

#### Scenario: Default tool from query

- **WHEN** the operator opens `/?view=status`
- **THEN** the Status tool is the active view

#### Scenario: Memory tool from query

- **WHEN** the operator opens `/?view=memory`
- **THEN** the Memory tool is the active view

#### Scenario: Project tool from query

- **WHEN** the operator opens `/?view=project`
- **THEN** the Project tool is the active view

#### Scenario: Template tool from query

- **WHEN** the operator opens `/?view=template`
- **THEN** the Template tool is the active view

#### Scenario: Settings tool keeps inner sections

- **GIVEN** the Settings tool is active
- **WHEN** the operator selects the Brain section
- **THEN** the Brain settings section is visible
- **AND** the top-level tool remains Settings

#### Scenario: Switching top-level tools does not save

- **GIVEN** the operator has edited a settings field without saving
- **WHEN** the operator selects the Status tool
- **THEN** the Status tool is visible
- **AND** the unsaved settings edit remains until Save or a full reload
