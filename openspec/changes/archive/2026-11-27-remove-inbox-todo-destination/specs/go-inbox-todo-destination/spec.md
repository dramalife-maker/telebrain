## ADDED Requirements

### Requirement: mytodo sink is idempotent

The mytodo sink SHALL return the existing todo id when a todo from the same inbox source already exists, so a retried add creates no second todo.

#### Scenario: Retried add returns the same todo

- **GIVEN** a candidate whose add created a todo and then crashed before the candidate was marked captured
- **WHEN** the add is retried after the claim lease expires
- **THEN** the mytodo sink returns the existing todo id and no second todo is created

## REMOVED Requirements

### Requirement: Todo destination parity

**Reason**: The todo destination setting and the `mcp_agent` sink are removed; inbox todos are always local.
**Migration**: `Test_Inbox_TodoDestination_MytodoMarker` keeps covering the local path.

### Requirement: Sinks are idempotent and do not leak the token

**Reason**: Replaced by "mytodo sink is idempotent"; the destination token no longer exists.
**Migration**: None.
