# permission-bypass-mode Specification

## Purpose

TBD - created by archiving change 'add-permission-bypass-mode'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/permissions.rs`（`decide()` 的 bypass 分支）、
`src/main.rs`（bypass 用 `AtomicBool` 取代 Python 版幾乎是空殼的 `Executor`，process
重開回到 `config.yaml` 的 `permissions.bypass_default`）、`src/commands.rs`（`/bypass
on|off`）、`src/brain.rs`（`GlobalGate`/`ProjectGate` 讀 `bypass_source`）。文件說明
見根目錄 `README.md`「全域 bypass」一節。

## Requirements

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


<!-- @trace
source: remove-permission-bypass-toggle
updated: 2026-08-27
code:
  - src/brain.rs
  - src/agents/profiles/claude_code.rs
  - src/agents/profile.rs
  - src/settings/page.html
  - src/db/settings.rs
  - README.md
  - src/agents/profiles/cursor.rs
  - src/placeholder_status.rs
  - src/agents/acp.rs
  - src/scheduler.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/commands.rs
  - examples/acp_smoke.rs
  - config.example.yaml
  - src/agents/base.rs
  - src/agents/profiles/kiro.rs
  - src/agents/profiles/codex.rs
  - src/db/store.rs
  - src/permissions.rs
  - src/main.rs
  - src/db/schema.sql
-->

---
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

<!-- @trace
source: remove-permission-bypass-toggle
updated: 2026-08-27
code:
  - src/brain.rs
  - src/agents/profiles/claude_code.rs
  - src/agents/profile.rs
  - src/settings/page.html
  - src/db/settings.rs
  - README.md
  - src/agents/profiles/cursor.rs
  - src/placeholder_status.rs
  - src/agents/acp.rs
  - src/scheduler.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/commands.rs
  - examples/acp_smoke.rs
  - config.example.yaml
  - src/agents/base.rs
  - src/agents/profiles/kiro.rs
  - src/agents/profiles/codex.rs
  - src/db/store.rs
  - src/permissions.rs
  - src/main.rs
  - src/db/schema.sql
-->