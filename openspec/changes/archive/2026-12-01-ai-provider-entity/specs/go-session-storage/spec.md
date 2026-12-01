## REMOVED Requirements

### Requirement: Agent profile is constrained in the database

**Reason**: `agents.profile` is removed; the tool kind lives on `providers.kind`, which carries the same five-value CHECK (see `settings-sqlite-store` "AI Providers hold how a tool is launched").
**Migration**: Agents reference a provider through `provider_id`.

## ADDED Requirements

### Requirement: Provider kind is constrained in the database

The `providers.kind` column SHALL accept only `claude-code`, `cursor`, `codex`, `agy` and `kiro`, enforced by a CHECK constraint.

#### Scenario: Unknown kind is refused

- **WHEN** a provider row is inserted with kind `unknown`
- **THEN** the insert fails with a constraint error
