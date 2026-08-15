## MODIFIED Requirements

### Requirement: App-level tools

The desktop UI SHALL present exactly four top-level tools in a left navigation: Status, Logs, Memory, and Settings. The Settings tool SHALL contain the existing settings sections (including Chat, Brain, Agent, and System, and any first-run simple form). Save and Apply SHALL appear only while the Settings tool is active and SHALL still submit the whole configuration. The Status, Logs, and Memory tools SHALL NOT show Save or Apply.

#### Scenario: Default tool from query

- **WHEN** the operator opens `/?view=status`
- **THEN** the Status tool is the active view

#### Scenario: Memory tool from query

- **WHEN** the operator opens `/?view=memory`
- **THEN** the Memory tool is the active view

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

## ADDED Requirements

### Requirement: Desktop memory management tool

The Memory tool SHALL let the operator list all durable memory rows, add a row (global or with explicit chat_id and optional message_thread_id), edit a row's content in place without changing its scope, and delete a row by id. The tool SHALL call same-origin loopback REST under `/api/memories`. When the desktop settings state has no database store (for example setup mode), the tool SHALL show an unavailable notice and memory mutating requests SHALL fail without writing.

#### Scenario: List shows every scope

- **GIVEN** a global memory and a thread-scoped memory exist
- **WHEN** the Memory tool loads the list
- **THEN** both rows appear with id, content, and scope indication

#### Scenario: Edit changes only content

- **GIVEN** a memory with id `7` scoped to chat `C` thread `T` and content `舊`
- **WHEN** the operator saves content `新` for id `7`
- **THEN** that row's content is `新`
- **AND** its chat_id and message_thread_id remain `C` and `T`

#### Scenario: Unavailable without store

- **GIVEN** the application is in setup mode without a store on the settings state
- **WHEN** the operator opens the Memory tool
- **THEN** an unavailable notice is shown
- **AND** no memory row is written

