# acp-agent-profiles Specification

## Purpose

TBD - created by archiving change 'add-cursor-acp-worker'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/agents/base.rs`（`AgentProfile` trait 介面）、
`src/agents/profile.rs` + `src/agents/profiles/{claude_code,cursor,kiro}.rs`（各家協定差異用
trait 多型隔開，取代 Python 版的 if/switch 分支）、`src/agents/acp.rs`（backend 套用 profile）、
`src/config.rs`（profile 名稱解析）、`src/scheduler.rs`（排程觸發附加 telebrain MCP 不解析
使用者 MCP 檔）。

## Requirements

### Requirement: ACP backend applies a named agent profile

The ACP backend SHALL accept a named agent profile when constructed, and SHALL apply that profile's protocol quirks during session open and resume. Profiles that are not Cursor-specific SHALL preserve the existing Claude Code ACP behavior for mode ids, lack of authenticate, and permission option selection.

#### Scenario: Default or Claude profile keeps Claude mode ids

- **WHEN** a session is opened with the Claude Code profile (or the default profile equivalent to current behavior)
- **THEN** the backend sets session mode using mode id `default` for ask and `plan` for plan

##### Example: Claude ask mode mapping

- **GIVEN** profile is Claude Code
- **WHEN** `open_session` is called with mode ask
- **THEN** `set_session_mode` is invoked with mode_id `default`

#### Scenario: Unknown profile fails fast at construction or config load

- **WHEN** configuration references an agent profile name that telebrain does not define
- **THEN** startup or backend construction fails with an error that names the unknown profile and the known profiles


<!-- @trace
source: add-cursor-acp-worker
updated: 2026-08-03
code:
  - src/telebrain/agents/profiles.py
  - config.example.yaml
  - src/telebrain/__main__.py
  - README.md
  - src/telebrain/agents/acp.py
  - src/telebrain/config.py
tests:
  - tests/test_acp.py
  - tests/test_config.py
  - tests/test_profiles.py
  - tests/test_main.py
-->

---
### Requirement: Profile owns auth, resume, and mode mapping

Each profile SHALL declare: whether `authenticate` runs after `initialize` (and which method id), how ask/plan map to ACP mode ids, and which resume RPC to call (`resume_session` vs Cursor/Kiro `session/load` equivalent exposed by the SDK). The backend SHALL NOT hard-code Claude-only values outside the Claude profile.

#### Scenario: Cursor profile authenticates before new session

- **WHEN** a session is opened with the Cursor profile and the agent advertises `cursor_login`
- **THEN** the backend calls authenticate with method id `cursor_login` before `session/new` (or equivalent)

#### Scenario: Claude profile does not call authenticate

- **WHEN** a session is opened with the Claude Code profile
- **THEN** the backend does not call authenticate after initialize

#### Scenario: Kiro profile does not call authenticate

- **WHEN** a session is opened with the Kiro profile
- **THEN** the backend does not call authenticate after initialize, because Kiro authenticates out-of-band via `kiro-cli login` and its `initialize` response advertises no auth methods when already logged in

#### Scenario: Kiro profile maps ask/plan to Kiro mode ids

- **WHEN** a session is opened with the Kiro profile
- **THEN** the backend sets session mode using mode id `kiro_default` for ask and `kiro_planner` for plan

#### Scenario: Kiro profile resumes via load_session

- **WHEN** a session is resumed with the Kiro profile
- **THEN** the backend calls the connection's `load_session` method, matching Kiro's advertised `agentCapabilities.loadSession` support


<!-- @trace
source: add-kiro-acp-worker
updated: 2026-08-04
code:
  - config.example.yaml
  - src/telebrain/config.py
  - README.md
  - src/telebrain/agents/profiles.py
tests:
  - tests/test_config.py
  - tests/test_main.py
  - tests/test_profiles.py
-->

---
### Requirement: Blocking vendor extensions never hang the worker

When an agent invokes a blocking client extension method that telebrain does not fully implement (including Cursor `cursor/ask_question` and `cursor/create_plan`), the ACP client SHALL respond promptly with a skip, reject, or cancelled outcome so the agent process does not block indefinitely. Notification-only extensions SHALL be accepted as no-ops (no client error, no required user interaction).

#### Scenario: Cursor ask_question is declined without hanging

- **WHEN** Cursor sends a blocking `cursor/ask_question` request during a worker prompt
- **THEN** the client returns a skipped or cancelled outcome and the prompt continues or ends with a normal stop reason rather than hanging until timeout solely for lack of a handler

<!-- @trace
source: add-cursor-acp-worker
updated: 2026-08-03
code:
  - src/telebrain/agents/profiles.py
  - config.example.yaml
  - src/telebrain/__main__.py
  - README.md
  - src/telebrain/agents/acp.py
  - src/telebrain/config.py
tests:
  - tests/test_acp.py
  - tests/test_config.py
  - tests/test_profiles.py
  - tests/test_main.py
-->

---
### Requirement: Scheduled sessions attach telebrain MCP without parsing user MCP files

Callers that open scheduled agent ACP sessions SHALL obtain the telebrain built-in `McpServerRef` from application wiring (the same MCP URL/token/name used by the resident brain path) and SHALL pass it as `mcp_servers`. Those callers SHALL NOT parse Cursor or Claude user-scope MCP config files at the schedule call site. Agent-family protocol quirks remain owned by the agent profile; the hybrid attach of telebrain MCP is independent of per-profile user-MCP file resolvers.

#### Scenario: Scheduler does not parse Cursor or Claude MCP files

- **WHEN** a scheduled agent session is opened for a catalog agent
- **THEN** the `mcp_servers` argument includes the telebrain built-in server supplied by app wiring, and the scheduler module does not read `.cursor/mcp.json` or Claude JSON `mcpServers` to build that list

<!-- @trace
source: schedule-hybrid-user-mcp
updated: 2026-08-06
code:
  - uv.lock
  - src/telebrain/__main__.py
  - src/telebrain/scheduler.py
  - scripts/spike_mcp_add_vs_replace.py
tests:
  - tests/test_scheduler.py
-->

---
### Requirement: Profile owns agent CLI skip-permission spawn args

Each agent profile SHALL declare how skip-permission CLI flags are applied when building spawn argv. Claude Code and Cursor SHALL add their flags only when `skip_agent_permissions` is true. Kiro SHALL always append `--trust-all-tools`. Codex SHALL always append `--yolo`. If the configured base args already contain the same flag tokens, the profile SHALL NOT duplicate them. Antigravity is out of scope until a profile exists.

#### Scenario: Kiro always trusts tools

- **WHEN** a Kiro profile session is spawned with any `skip_agent_permissions` value
- **THEN** the argv includes `--trust-all-tools` after the base args (for example `kiro-cli acp --trust-all-tools`)

#### Scenario: Codex always uses yolo

- **WHEN** a Codex profile session is spawned with any `skip_agent_permissions` value
- **THEN** the argv includes `--yolo`

#### Scenario: Duplicate flags are not appended twice

- **WHEN** the configured base args already include a profile's skip-permission flag token
- **THEN** spawn argv still contains that token only once

##### Example: Kiro base already trusts tools

- **GIVEN** Kiro base args are `["acp", "--trust-all-tools"]`
- **WHEN** spawn argv is built
- **THEN** `--trust-all-tools` appears exactly once in the argv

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

---
### Requirement: Profile owns default command and base args

Each known agent profile SHALL declare a default spawn command and default base args. When an agent config omits `command` or leaves it empty, spawn SHALL use that profile's default command. When the agent config omits `args` (the key is absent), spawn SHALL use that profile's default base args. When `args` is present, including an empty list, spawn SHALL use the configured args. When `command` is present and non-empty, spawn SHALL use that command. Windows path resolution for `.cmd` / `.exe` SHALL still apply to the resolved command string.

#### Scenario: Omitted command and args use profile defaults

- **WHEN** config contains an enabled agent with `profile: kiro` and no `command` or `args` keys
- **THEN** spawn uses command `kiro-cli` and base args `["acp"]`

##### Example: profile defaults

| profile | default command | default args |
| --- | --- | --- |
| claude-code | claude-agent-acp | [] |
| cursor | agent | ["acp"] |
| kiro | kiro-cli | ["acp"] |
| codex | codex | [] |

#### Scenario: Explicit command overrides the profile default

- **WHEN** config contains an agent with `profile: kiro` and `command: kiro-cli.exe`
- **THEN** spawn uses command `kiro-cli.exe`
- **AND** omitted args still default to `["acp"]`

#### Scenario: Explicit empty args are not replaced by profile defaults

- **WHEN** config contains an agent with `profile: cursor`, `command: agent`, and `args: []`
- **THEN** spawn base args are empty before profile skip-permission flags are applied

<!-- @trace
source: bind-agent-cli-to-profile
updated: 2026-08-17
code:
  - src/scheduler.rs
  - src/config.rs
  - src/main.rs
  - src/settings/page.html
  - README.md
  - src/mcp/tools.rs
  - src/brain.rs
  - src/settings/tests.rs
  - config.example.yaml
-->

---
### Requirement: Profile owns model list

Each known agent profile SHALL expose a model list. Profiles that have a non-interactive vendor CLI list command SHALL spawn that command using the given command binary and parse model ids from its output. The Claude Code profile SHALL NOT spawn a CLI to list models; its list SHALL come from the seeder catalog. A parse or spawn failure SHALL return an error to the caller and SHALL NOT invent a list.

#### Scenario: Kiro lists models via CLI

- **WHEN** `list_models` runs for the kiro profile with a command that prints a JSON model list
- **THEN** the returned entries include the model ids from that output

#### Scenario: Claude Code does not spawn a list CLI

- **WHEN** `list_models` runs for the claude-code profile
- **THEN** the implementation does not require a vendor `model list` subprocess to succeed
- **AND** the returned ids include the seeder ids such as `haiku` and `opus`

<!-- @trace
source: profile-model-list-cache
updated: 2026-08-19
code:
  - src/agents/profiles/kiro.rs
  - src/settings/handlers.rs
  - src/brain.rs
  - src/chat/mod.rs
  - src/chat/telegram.rs
  - src/mcp/relay.rs
  - src/mcp/server.rs
  - src/agents/profiles/claude_code.rs
  - src/db/userdata.rs
  - src/mcp/tools.rs
  - src/db/schema.sql
  - src/agents/profiles/cursor.rs
  - src/commands.rs
  - src/settings/tests.rs
  - src/db/store.rs
  - src/agents/profiles/codex.rs
  - src/scheduler.rs
  - src/settings/page.html
  - src/agents/profile.rs
  - src/projects.rs
-->