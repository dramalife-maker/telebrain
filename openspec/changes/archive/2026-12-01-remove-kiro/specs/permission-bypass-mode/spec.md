## MODIFIED Requirements

### Requirement: Agent sessions always spawn with skip-permission flags

Opening or resuming an ACP agent session SHALL always pass each profile's skip-permission spawn behavior, regardless of trigger (chat or schedule). `OpenSessionOptions` and `AgentProfile` spawn-argument construction SHALL NOT take a `skip_agent_permissions` parameter. Claude Code and Cursor profiles SHALL unconditionally include their skip-permission flags in the spawned argv.

#### Scenario: Claude session always includes permission-mode flag

- **WHEN** a Claude Code profile session is opened for any trigger
- **THEN** the spawned argv includes `--permission-mode` and `bypassPermissions`

#### Scenario: Cursor session always includes force flag

- **WHEN** a Cursor profile session is opened for any trigger
- **THEN** the spawned argv includes `--force` before the configured base args

#### Scenario: Codex profile is unaffected

- **WHEN** a Codex profile session is opened
- **THEN** the spawned argv includes that profile's own unconditional flag (`--yolo`) exactly as before this change
