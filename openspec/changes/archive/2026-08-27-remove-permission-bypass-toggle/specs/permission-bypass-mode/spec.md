## REMOVED Requirements

### Requirement: User can toggle a global permission bypass via slash command

**Reason**: The bypass flag is being removed entirely; there is no longer a runtime toggle to expose via a slash command.

**Migration**: Operators SHALL stop sending `/bypass on|off`. Telebrain no longer recognizes this command; any message starting with `/bypass` is forwarded to the brain as ordinary chat text like any other unrecognized command.

### Requirement: Bypass converts ASK to ALLOW without affecting DENY

**Reason**: Superseded by the "Non-MCP-tool permission decisions are always allowed except hard-coded deny cases" requirement, which describes the same DENY-preserving behavior without a bypass flag to condition it on.

**Migration**: No operator action required. The decisions this requirement described for `bypass = true` are now unconditional.

### Requirement: Process restart resets bypass to its configured default

**Reason**: There is no bypass flag and no `permissions.bypass_default` setting left to initialize on startup.

**Migration**: No operator action required. `app_settings.permissions_bypass_default` is dropped from the database during the next startup's schema migration.

### Requirement: Bypass state is visible during and after each run

**Reason**: A visibility marker for a permanently-on state carries no information; every run would show the same marker.

**Migration**: No operator action required. Status messages and final reports no longer carry a bypass-specific prefix or distinct audit label.

### Requirement: Bypass also gates the brain's direct file and shell actions

**Reason**: Superseded by the "Non-MCP-tool permission decisions are always allowed except hard-coded deny cases" requirement, which states the same allow behavior for non-MCP-tool-kind requests without conditioning on a bypass flag.

**Migration**: No operator action required.

### Requirement: Documentation states bypass prerequisites and risk

**Reason**: There is no bypass command or setting left to document.

**Migration**: README and operator documentation SHALL remove the bypass section.

### Requirement: Bypass spawns agent CLI with profile skip-permission flags

**Reason**: Superseded by the "Agent sessions always spawn with skip-permission flags" requirement, which makes this behavior unconditional instead of gated by a flag.

**Migration**: No operator action required.

## ADDED Requirements

### Requirement: Non-MCP-tool permission decisions are always allowed except hard-coded deny cases

`permissions::decide()` SHALL NOT have an `Ask` outcome and SHALL NOT take a bypass parameter. For any `Context` whose action, trigger, `writable`, `is_self`, and `in_scope` values previously produced `Decision::Ask` under the removed bypass mechanism, `decide()` SHALL return `Decision::Allow`. `decide()` SHALL continue to return `Decision::Deny` for exactly these cases, unconditionally: `in_scope = false`; `is_self = true` with `trigger = Schedule`; `writable = false` with `action = Write` (any trigger); `writable = false` with `action = Shell` and `trigger = Schedule`. All other combinations SHALL return `Decision::Allow`. The resident brain's permission gate SHALL allow any permission request whose kind is not the MCP-tool kind, and SHALL continue to decide MCP-tool-kind requests solely by the existing tool-name allowlist, independent of this requirement.

#### Scenario: Read-only project chat-triggered shell is now allowed

- **WHEN** a CHAT-triggered permission check has `writable=false`, `action=Shell`, `is_self=false`, `in_scope=true`
- **THEN** `decide()` returns `Decision::Allow`

#### Scenario: Chat-triggered self-modification is now allowed

- **WHEN** a CHAT-triggered permission check has `is_self=true`
- **THEN** `decide()` returns `Decision::Allow`

#### Scenario: Unregistered path is still denied

- **WHEN** a permission check has `in_scope=false`
- **THEN** `decide()` returns `Decision::Deny`

#### Scenario: Self-modification via schedule is still denied

- **WHEN** a permission check has `is_self=true` and `trigger=Schedule`
- **THEN** `decide()` returns `Decision::Deny`

#### Scenario: Write to a read-only project is still denied

- **WHEN** a permission check has `writable=false` and `action=Write`, for any trigger
- **THEN** `decide()` returns `Decision::Deny`

#### Scenario: Read-only project scheduled shell is still denied

- **WHEN** a permission check has `writable=false`, `action=Shell`, `trigger=Schedule`
- **THEN** `decide()` returns `Decision::Deny`

#### Scenario: Brain allows a non-MCP-tool-kind direct action

- **WHEN** the resident brain session receives a permission request whose kind is not the MCP-tool kind
- **THEN** the action is allowed without consulting any bypass state

#### Scenario: MCP tool allowlist is unaffected

- **WHEN** the brain session receives a permission request whose kind is the MCP-tool kind
- **THEN** the outcome depends only on whether the tool's title is in the existing allowlist

##### Example: decision table without bypass

| writable | action | trigger | is_self | in_scope | Decision |
| -------- | ------ | ------- | ------- | -------- | -------- |
| false | shell | chat | false | true | allow |
| false | write | chat | true | true | allow |
| false | write | schedule | true | true | deny |
| false | write | chat | false | true | deny |
| false | shell | schedule | false | true | deny |
| false | shell | chat | false | false | deny |

### Requirement: Agent sessions always spawn with skip-permission flags

Opening or resuming an ACP agent session SHALL always pass each profile's skip-permission spawn behavior, regardless of trigger (chat or schedule). `OpenSessionOptions` and `AgentProfile` spawn-argument construction SHALL NOT take a `skip_agent_permissions` parameter. Claude Code and Cursor profiles SHALL unconditionally include their skip-permission flags in the spawned argv.

#### Scenario: Claude session always includes permission-mode flag

- **WHEN** a Claude Code profile session is opened for any trigger
- **THEN** the spawned argv includes `--permission-mode` and `bypassPermissions`

#### Scenario: Cursor session always includes force flag

- **WHEN** a Cursor profile session is opened for any trigger
- **THEN** the spawned argv includes `--force` before the configured base args

#### Scenario: Kiro and Codex profiles are unaffected

- **WHEN** a Kiro or Codex profile session is opened
- **THEN** the spawned argv includes that profile's own unconditional flags (`--trust-all-tools`, `--yolo`) exactly as before this change
