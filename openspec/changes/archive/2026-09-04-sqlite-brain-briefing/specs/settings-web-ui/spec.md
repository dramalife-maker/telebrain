## ADDED Requirements

### Requirement: Settings UI can edit the brain briefing template

The Settings page Brain section SHALL include a multi-line control for the brain briefing template. The control SHALL load the current stored value (empty when the database value is NULL). Saving an empty value SHALL clear the stored template (persist NULL). The control's help text SHALL state that an empty value uses the built-in default and that `{{agents}}` is the agent-list placeholder. The page SHALL NOT claim that saving immediately rebriefs an already-open session.

#### Scenario: Brain section shows briefing editor

- **WHEN** the operator opens the Settings page with an existing config
- **THEN** the Brain section contains a multi-line field for the briefing template

#### Scenario: Empty briefing field saves as cleared

- **WHEN** the operator clears the briefing field and saves settings successfully
- **THEN** the persisted `brain_briefing` value is NULL

