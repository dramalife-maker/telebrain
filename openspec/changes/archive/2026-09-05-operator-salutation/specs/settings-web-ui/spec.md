## MODIFIED Requirements

### Requirement: Settings UI can edit the brain briefing template

The Settings page Brain section SHALL include a multi-line control for the brain briefing template. The control SHALL load the current stored value (empty when the database value is NULL). Saving an empty value SHALL clear the stored template (persist NULL). The control's help text SHALL state that an empty value uses the built-in default and that `{{agents}}` is the agent-list placeholder and `{{operator}}` is the operator-salutation placeholder. The page SHALL NOT claim that saving immediately rebriefs an already-open session.

#### Scenario: Brain section shows briefing editor

- **WHEN** the operator opens the Brain section
- **THEN** the Brain section contains a multi-line field for the briefing template

#### Scenario: Empty briefing save clears stored template

- **WHEN** the operator saves an empty briefing field
- **THEN** the persisted `brain_briefing` value is NULL

## ADDED Requirements

### Requirement: Brain section includes operator salutation field

The Settings page Brain section SHALL include a single-line control for the operator salutation bound to `brain.operator_salutation`. The control SHALL load the current stored value (empty when NULL). Help text SHALL state that an empty value means hello and briefing do not use a special address, and that briefing templates may use `{{operator}}`. Saving an empty value SHALL persist NULL. Saving SHALL NOT claim to rebrief an already-open session.

#### Scenario: Brain section shows salutation field

- **WHEN** the operator opens the Brain section
- **THEN** the Brain section contains a single-line field for operator salutation

#### Scenario: Empty salutation save clears stored value

- **WHEN** the operator saves an empty salutation field
- **THEN** the persisted `operator_salutation` value is NULL
