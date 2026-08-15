## ADDED Requirements

### Requirement: Bypass spawns agent CLI with profile skip-permission flags

When opening or resuming an ACP agent session with `skip_agent_permissions` set true (global bypass enabled, or an agent schedule trigger), the system SHALL pass that flag into the agent profile spawn path so the child process argv includes the profile's bypass-gated skip-permission flags. Sessions opened with `skip_agent_permissions` false SHALL NOT receive those bypass-gated flags. The existing PermissionGate bypass behavior (ASK→ALLOW, DENY unchanged) SHALL remain in effect independently of these CLI flags.

#### Scenario: Claude session under bypass includes permission-mode flag

- **WHEN** a Claude Code profile session is opened with `skip_agent_permissions` true
- **THEN** the spawned argv includes `--permission-mode` and `bypassPermissions`

#### Scenario: Cursor session under bypass includes force flag

- **WHEN** a Cursor profile session is opened with `skip_agent_permissions` true
- **THEN** the spawned argv includes `--force` before the configured base args (for example `agent --force acp`)

#### Scenario: Claude or Cursor without skip omits gated flags

- **WHEN** a Claude Code or Cursor profile session is opened with `skip_agent_permissions` false
- **THEN** the spawned argv does not include that profile's bypass-gated skip-permission flags

#### Scenario: Agent schedule opens sessions with skip enabled

- **WHEN** a `kind=agent` schedule triggers and opens a catalog agent ACP session
- **THEN** `skip_agent_permissions` is true for that open so bypass-gated profiles receive their skip-permission flags
