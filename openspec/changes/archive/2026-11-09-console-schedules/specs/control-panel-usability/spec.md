## REMOVED Requirements

### Requirement: Keyboard accessible schedule drawer

**Reason**: The schedule drawer is removed; schedules are edited in the Schedule tool detail column.

**Migration**: Use the `schedule-console` requirements; the detail column is part of the page and needs no focus trap.

### Requirement: Shell stays inert behind the schedule drawer

**Reason**: The schedule drawer is removed, so nothing makes the shell inert.

**Migration**: None; the Schedule tool detail column keeps the shell interactive.
