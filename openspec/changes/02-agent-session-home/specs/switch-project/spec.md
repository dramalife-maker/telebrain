## REMOVED Requirements

### Requirement: /project switch rebinds the current chat or topic session to a named enabled project

**Reason**: The owner removed topic-to-project binding (2026-12-03).

**Migration**: Projects are reached through the accessible project list of the agent (`agent-home`, `agent-session-home`); an agent that should work mainly in one project gets that project as its home.

### Requirement: /project switch none clears the project binding

**Reason**: The owner removed topic-to-project binding (2026-12-03).

**Migration**: None; sessions have no project binding.

### Requirement: Switching project preserves the agent binding

**Reason**: The owner removed topic-to-project binding (2026-12-03).

**Migration**: None.

### Requirement: Invalid or missing /project switch name is rejected without mutating the session

**Reason**: The owner removed topic-to-project binding (2026-12-03).

**Migration**: None.

### Requirement: A rebuilt session receives both system prompt layers

**Reason**: The project system prompt layer is removed; the thread layer is covered by `session-system-prompt`.

**Migration**: `session-system-prompt` "A freshly created underlying session receives both system prompt layers".
