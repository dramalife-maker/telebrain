## ADDED Requirements

### Requirement: Settings UI can load the built-in brain briefing default into the editor

The Settings page Brain section SHALL provide a control that loads the built-in default brain briefing template into the multi-line briefing field. Activating that control SHALL set the field value to the built-in default text (including the `{{agents}}` placeholder) without persisting settings by itself. The page SHALL obtain that default text from the settings config API response (read-only defaults payload), not from a second hardcoded copy in page markup. If the defaults payload is missing, the control SHALL NOT clear a non-empty briefing field.

#### Scenario: Brain section shows load-default control

- **WHEN** the operator opens the Settings page
- **THEN** the Brain section contains a control to load the built-in briefing default

#### Scenario: Load default fills the editor without saving

- **WHEN** the operator activates the load-default control
- **AND** the config API has provided `defaults.brain_briefing`
- **THEN** the briefing multi-line field equals that default string
- **AND** the system does not persist settings solely because of that activation
