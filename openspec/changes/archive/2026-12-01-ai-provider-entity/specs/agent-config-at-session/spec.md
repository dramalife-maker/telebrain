## MODIFIED Requirements

### Requirement: Open or rebuild ACP session reads agent row from SQLite

When the system opens a new ACP session or force-rebuilds one for a named agent (chat open/rebuild paths including `/reset` and `/agent`, and each scheduler agent run), it SHALL load that agent's row and its provider's row from SQLite at that moment and SHALL use the provider's kind, effective command, effective args and environment variables, and the agent's `model` and `effort`, to construct the backend and session options. The system MUST NOT use the process-start in-memory catalog as the source of kind, command or environment for those open/rebuild paths.

#### Scenario: Provider change without process restart

- **WHEN** the running process still holds an in-memory catalog entry for agent `crm-devops` using a `kiro` provider
- **AND** the `agents` row for `crm-devops` has been updated to reference the `Cursor` provider without an apply-and-restart
- **AND** the system opens a new ACP session for `crm-devops`
- **THEN** the spawned ACP command uses the cursor defaults (`agent` with `acp` args) rather than `kiro-cli`

#### Scenario: Live slot unchanged until rebuild

- **WHEN** a chat thread already holds a live ACP session for an agent
- **AND** the agent or its provider row is updated
- **AND** a new user message arrives without force-rebuild and before session TTL expiry
- **THEN** the system continues the existing live session and does not spawn a replacement ACP process solely because of the table update
