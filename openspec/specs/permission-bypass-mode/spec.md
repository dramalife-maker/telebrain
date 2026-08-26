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

### Requirement: User can toggle a global permission bypass via slash command

The system SHALL expose a Telegram slash command `/bypass on|off` that toggles an in-memory, process-lifetime flag. Messages that look like this command MUST be handled on the deterministic command path and MUST NOT be forwarded to the brain as a normal user prompt. The brain SHALL NOT have any tool or code path that toggles this flag; it is reachable only via this slash command.

#### Scenario: Bypass on stops future ASK prompts

- **WHEN** the allowed user sends `/bypass on` in an allowed chat
- **THEN** telebrain confirms the new state and subsequent CHAT-triggered permission checks that would have resulted in `Decision.ASK` are treated as `Decision.ALLOW` instead

#### Scenario: Bypass off restores normal prompting

- **WHEN** the allowed user sends `/bypass off` after having enabled it
- **THEN** telebrain confirms the new state and subsequent CHAT-triggered permission checks that would result in `Decision.ASK` prompt the user again as before

#### Scenario: Malformed bypass command shows usage

- **WHEN** the user sends `/bypass` with no argument or an argument other than `on`/`off`
- **THEN** telebrain replies with the command usage text and does not change the flag's state

---
### Requirement: Bypass converts ASK to ALLOW without affecting DENY

When the bypass flag is enabled, `permissions.decide()` SHALL return `Decision.ALLOW` for every `Context` that would otherwise resolve to `Decision.ASK`, including the `is_self` case. `permissions.decide()` SHALL continue to return `Decision.DENY` unchanged for any `Context` that would resolve to `Decision.DENY` regardless of the bypass flag's value.

#### Scenario: Bypass allows a non-self shell command that would normally ask

- **WHEN** bypass is enabled and a CHAT-triggered permission check has `writable=False`, `action=SHELL`, `is_self=False`, `in_scope=True`
- **THEN** `decide()` returns `Decision.ALLOW`

#### Scenario: Bypass allows the is_self case that would normally ask

- **WHEN** bypass is enabled and a CHAT-triggered permission check has `is_self=True`
- **THEN** `decide()` returns `Decision.ALLOW`

#### Scenario: Bypass does not override DENY

- **WHEN** bypass is enabled and a permission check has `in_scope=False`, or has `is_self=True` with a SCHEDULE trigger, or has `writable=False` with `action=WRITE` (any trigger), or has `writable=False` with `action=SHELL` and a SCHEDULE trigger
- **THEN** `decide()` returns `Decision.DENY`, unaffected by the bypass flag

##### Example: bypass truth table

`action=WRITE` with `writable=False` is always `deny`, never `ask` — bypass has nothing to override there. Only `action=SHELL` reaches an `ask` outcome outside the `is_self` case.

| writable | action | trigger | is_self | in_scope | bypass | Decision |
| -------- | ------ | ------- | ------- | -------- | ------ | -------- |
| false | shell | chat | false | true | false | ask |
| false | shell | chat | false | true | true | allow |
| false | write | chat | true | true | false | ask |
| false | write | chat | true | true | true | allow |
| false | write | schedule | true | true | true | deny |
| false | write | chat | false | true | true | deny |
| false | shell | schedule | false | true | true | deny |

---
### Requirement: Process restart resets bypass to its configured default

On process startup, the bypass flag SHALL be initialized from `permissions.bypass_default` in the settings store (defaulting to `false` when unset), and MUST NOT be restored from any prior runtime-only state. When the configured default is `true`, telebrain SHALL emit a warning in its log output and MUST include a warning in the first chat message it sends to the operator group after startup.

#### Scenario: Default false keeps bypass off after restart

- **WHEN** telebrain starts with no `permissions.bypass_default` configured (or set to `false`)
- **THEN** the bypass flag is `false` regardless of its state before the previous shutdown

#### Scenario: Default true warns on startup

- **WHEN** telebrain starts with `permissions.bypass_default` set to `true` in the settings store
- **THEN** the bypass flag is initialized to `true`, a warning is written to the log, and the startup chat message sent to the operator group includes a warning that bypass is active


<!-- @trace
source: config-to-sqlite
updated: 2026-08-26
code:
  - src/settings/handlers.rs
  - src/db/settings.rs
  - src/db/schema.sql
  - src/tray/mod.rs
  - CHANGELOG.md
  - src/db/mod.rs
  - src/db/store.rs
  - src/main.rs
  - src/cli.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/settings/state.rs
  - src/config.rs
  - config.example.yaml
  - README.md
-->

---
### Requirement: Bypass state is visible during and after each run

While the bypass flag is enabled, every CHAT-triggered run's repeatedly-edited status message SHALL be prefixed with a bypass indicator. This includes coarse-grained live-status placeholder edits defined by `placeholder-live-status` (thinking, tooling, still-working, and maybe-stuck labels). In a run's final report, any permission decision that was `Decision.ALLOW` only because the bypass flag overrode what would have been `Decision.ASK` SHALL be recorded distinctly from a decision that was `Decision.ALLOW` for another reason (writable project, read action) or from a decision the user answered directly through the chat prompt.

#### Scenario: Run status message shows bypass indicator

- **WHEN** bypass is enabled and a CHAT-triggered run is in progress
- **THEN** the run's status message text starts with a visible bypass marker

#### Scenario: Live-status placeholder shows bypass indicator

- **WHEN** bypass is enabled and a chat-triggered turn edits the placeholder to a coarse live-status label
- **THEN** that edited placeholder text starts with the same visible bypass marker used for other in-progress status messages

#### Scenario: Final report distinguishes bypass-allowed actions

- **WHEN** a run's final report lists actions from its audit trail
- **THEN** an action that was auto-allowed because bypass overrode an `ASK` is labeled differently from an action the user explicitly allowed, denied, or that was auto-allowed for a non-bypass reason


<!-- @trace
source: placeholder-live-status
updated: 2026-08-26
code:
  - src/lib.rs
  - examples/acp_smoke.rs
  - src/brain.rs
  - src/sessions.rs
  - src/agents/base.rs
  - src/placeholder_status.rs
  - src/agents/acp.rs
-->

---
### Requirement: Bypass also gates the brain's direct file and shell actions

The resident brain session's permission gate SHALL distinguish MCP-tool-kind requests (which continue to use the existing tool-name allowlist, unaffected by bypass) from any other kind (read/write/shell actions the underlying agent CLI can attempt directly). For non-MCP-tool-kind requests, the brain's gate SHALL allow the action when the global bypass flag is enabled, and SHALL deny it when bypass is disabled, using the same shared bypass flag `/bypass on|off` controls for worker runs — the brain SHALL NOT have a separate bypass flag.

#### Scenario: Bypass enabled allows the brain to act directly

- **WHEN** the global bypass flag is enabled and the brain session receives a permission request whose kind is not the MCP-tool kind
- **THEN** the action is allowed without prompting the user

#### Scenario: Bypass disabled keeps the brain unable to act directly

- **WHEN** the global bypass flag is disabled and the brain session receives a permission request whose kind is not the MCP-tool kind
- **THEN** the action is denied, matching the brain's existing behavior of only being able to reach project files or run shell commands by dispatching a worker

#### Scenario: MCP tool allowlist is unaffected by bypass

- **WHEN** the brain session receives a permission request whose kind is the MCP-tool kind
- **THEN** the outcome depends only on whether the tool's title is in the existing allowlist, regardless of the bypass flag's value

---
### Requirement: Documentation states bypass prerequisites and risk

README and operator documentation SHALL document the `/bypass on|off` command, the `permissions.bypass_default` setting (stored in SQLite `app_settings`), that enabling it (via command or default) removes confirmation prompts including for changes to telebrain's own source code and for the brain's own direct file/shell actions, and that the flag resets to its configured default on every process restart. Documentation SHALL NOT require operators to edit a YAML file to change `bypass_default`.

#### Scenario: Docs describe bypass_default without requiring YAML edits

- **WHEN** an operator reads the README bypass section
- **THEN** they find documentation of `bypass_default` and its effect
- **AND** they are directed to the settings UI or store-backed configuration, not to hand-editing `config.yaml`


<!-- @trace
source: config-to-sqlite
updated: 2026-08-26
code:
  - src/settings/handlers.rs
  - src/db/settings.rs
  - src/db/schema.sql
  - src/tray/mod.rs
  - CHANGELOG.md
  - src/db/mod.rs
  - src/db/store.rs
  - src/main.rs
  - src/cli.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/settings/state.rs
  - src/config.rs
  - config.example.yaml
  - README.md
-->

---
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

<!-- @trace
source: agent-cli-permission-skip
updated: 2026-08-15
code:
  - src/brain.rs
  - src/agents/profiles/kiro.rs
  - src/scheduler.rs
  - src/agents/profiles/cursor.rs
  - examples/acp_smoke.rs
  - src/agents/profile.rs
  - src/agents/base.rs
  - README.md
  - src/agents/profiles/claude_code.rs
  - src/agents/acp.rs
  - src/agents/profiles/codex.rs
-->