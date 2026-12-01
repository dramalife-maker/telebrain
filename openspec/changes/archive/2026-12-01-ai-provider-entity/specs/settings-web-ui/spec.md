## MODIFIED Requirements

### Requirement: Agent catalog selects CLI profile instead of command and args

The Agent catalog editor SHALL present an AI Provider selector whose options are the configured providers, shown by display name and stored as the provider id. The editor SHALL NOT present command, args or environment fields; those belong to the provider. Each row SHALL still include name, model, effort, enabled, and good_at. Collecting the form SHALL persist the selected provider id.

#### Scenario: Agent row has a provider and no command fields

- **WHEN** the operator opens the Agent section
- **THEN** each agent row shows an AI Provider selector
- **AND** the row does not show command, args or environment inputs

#### Scenario: Two agents share a provider

- **GIVEN** rows named `kiro` and `crm-devops` both choosing the `Kiro` provider
- **WHEN** the operator saves
- **THEN** both agents store that provider's id and remain distinct catalog keys
