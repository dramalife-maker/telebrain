## MODIFIED Requirements

### Requirement: Provider kind is constrained in the database

The `providers.kind` column SHALL accept only `claude-code`, `cursor`, `codex` and `agy`, enforced by a CHECK constraint.

#### Scenario: Unknown kind is refused

- **WHEN** a provider row is inserted with kind `unknown`
- **THEN** the insert fails with a constraint error
