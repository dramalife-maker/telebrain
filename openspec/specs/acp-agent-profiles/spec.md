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

The ACP backend SHALL accept a named agent profile when constructed, and SHALL apply that profile's protocol quirks during session open and resume. Profiles that are not Cursor-specific SHALL preserve Claude Code ACP behavior for mode ids owned by the Claude profile, lack of authenticate, and permission option selection, except that session modes SHALL be `Auto` and `Bypass` as mapped by that profile.

#### Scenario: Default or Claude profile maps Auto and Bypass mode ids

- **WHEN** a session is opened with the Claude Code profile
- **THEN** the backend sets session mode using the Claude profile's `mode_id` for the requested `SessionMode` (`Auto` or `Bypass`)

##### Example: Claude Auto mode mapping

- **GIVEN** profile is Claude Code
- **WHEN** `open_session` is called with mode `Auto`
- **THEN** `set_session_mode` is invoked with the Claude profile's Auto mode id

#### Scenario: Unknown profile fails fast at construction or config load

- **WHEN** configuration references an agent profile name that telebrain does not define
- **THEN** startup or backend construction fails with an error that names the unknown profile and the known profiles


<!-- @trace
source: session-mode-auto-bypass
updated: 2026-09-08
code:
  - src/brain.rs
  - src/agents/acp.rs
  - examples/acp_smoke.rs
  - src/scheduler.rs
  - src/agents/profiles/kiro.rs
  - tests/acp_init_timeout.rs
  - src/agents/base.rs
  - src/agents/profile.rs
  - src/followup.rs
  - src/inbox/classifier.rs
  - src/agents/profiles/codex.rs
  - src/agents/profiles/cursor.rs
  - src/agents/profiles/claude_code.rs
-->

---
### Requirement: Profile owns auth, resume, and mode mapping

Each profile SHALL declare: whether `authenticate` runs after `initialize` (and which method id), how `Auto` and `Bypass` map to ACP mode ids, and which resume RPC to call (`resume_session` vs Cursor/Kiro `session/load` equivalent exposed by the SDK). When a profile has no distinct Auto ACP mode id, its Auto mapping SHALL use the same mode id as Bypass. The backend SHALL NOT hard-code Claude-only values outside the Claude profile.

#### Scenario: Cursor profile authenticates before new session

- **WHEN** a session is opened with the Cursor profile and the agent advertises `cursor_login`
- **THEN** the backend calls authenticate with method id `cursor_login` before `session/new` (or equivalent)

#### Scenario: Claude profile does not call authenticate

- **WHEN** a session is opened with the Claude Code profile
- **THEN** the backend does not call authenticate after initialize

#### Scenario: Kiro profile does not call authenticate

- **WHEN** a session is opened with the Kiro profile
- **THEN** the backend does not call authenticate after initialize, because Kiro authenticates out-of-band via `kiro-cli login` and its `initialize` response advertises no auth methods when already logged in

#### Scenario: Kiro profile maps Auto and Bypass to Kiro mode ids

- **WHEN** a session is opened with the Kiro profile
- **THEN** the backend sets session mode using the Kiro profile's mode ids for `Auto` and `Bypass` (when Kiro has no distinct Auto id, Auto SHALL use the same mode id as Bypass)

#### Scenario: Kiro profile resumes via load_session

- **WHEN** a session is resumed with the Kiro profile
- **THEN** the backend calls the connection's `load_session` method, matching Kiro's advertised `agentCapabilities.loadSession` support


<!-- @trace
source: session-mode-auto-bypass
updated: 2026-09-08
code:
  - src/brain.rs
  - src/agents/acp.rs
  - examples/acp_smoke.rs
  - src/scheduler.rs
  - src/agents/profiles/kiro.rs
  - tests/acp_init_timeout.rs
  - src/agents/base.rs
  - src/agents/profile.rs
  - src/followup.rs
  - src/inbox/classifier.rs
  - src/agents/profiles/codex.rs
  - src/agents/profiles/cursor.rs
  - src/agents/profiles/claude_code.rs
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

Each agent profile SHALL build spawn argv from the configured base args and the requested `SessionMode`. For `Bypass`, Claude Code SHALL ensure `--permission-mode bypassPermissions`, Cursor SHALL ensure `--force`, Codex SHALL ensure `--yolo`, and Kiro SHALL ensure `--trust-all-tools`. For `Auto`, each profile SHALL apply its own Auto spawn policy; when the profile has no distinct Auto CLI behavior, it SHALL use the same skip-permission argv rules as `Bypass`. If the configured base args already contain the same flag tokens, the profile SHALL NOT duplicate them. Antigravity is out of scope until a profile exists.

#### Scenario: Bypass adds Kiro trust-all-tools

- **WHEN** a Kiro profile session is spawned with `SessionMode::Bypass`
- **THEN** the argv includes `--trust-all-tools` after the base args

#### Scenario: Bypass adds Codex yolo

- **WHEN** a Codex profile session is spawned with `SessionMode::Bypass`
- **THEN** the argv includes `--yolo`

#### Scenario: Duplicate flags are not appended twice

- **WHEN** the configured base args already include a profile's skip-permission flag token and mode is `Bypass`
- **THEN** spawn argv still contains that token only once

##### Example: Kiro base already trusts tools

- **GIVEN** Kiro base args are `["acp", "--trust-all-tools"]`
- **WHEN** spawn argv is built for `Bypass`
- **THEN** `--trust-all-tools` appears exactly once in the argv

#### Scenario: Profile without distinct Auto matches Bypass spawn

- **WHEN** a profile has no distinct Auto CLI policy and a session is spawned with `SessionMode::Auto`
- **THEN** the skip-permission portion of argv matches that profile's `Bypass` spawn rules


<!-- @trace
source: session-mode-auto-bypass
updated: 2026-09-08
code:
  - src/brain.rs
  - src/agents/acp.rs
  - examples/acp_smoke.rs
  - src/scheduler.rs
  - src/agents/profiles/kiro.rs
  - tests/acp_init_timeout.rs
  - src/agents/base.rs
  - src/agents/profile.rs
  - src/followup.rs
  - src/inbox/classifier.rs
  - src/agents/profiles/codex.rs
  - src/agents/profiles/cursor.rs
  - src/agents/profiles/claude_code.rs
-->

---
### Requirement: Profile owns default command and base args

Each known kind SHALL declare a default spawn command and default base args. When a provider's command is empty, spawn SHALL use that kind's default command. When a provider's args are null, spawn SHALL use that kind's default base args. When a provider's args are set, including an empty list, spawn SHALL use them. When a provider's command is non-empty, spawn SHALL use that command. Windows path resolution for `.cmd` / `.exe` SHALL still apply to the resolved command string.

#### Scenario: Empty command and null args use kind defaults

- **WHEN** an agent uses a `kiro` provider with empty command and null args
- **THEN** spawn uses command `kiro-cli` and base args `["acp"]`

##### Example: kind defaults

| kind | default command | default args |
| --- | --- | --- |
| claude-code | claude-agent-acp | ["--allowedTools", "mcp__*"] |
| cursor | agent | ["acp"] |
| kiro | kiro-cli | ["acp"] |
| codex | codex | [] |
| agy | agy | ["acp"] |

#### Scenario: Explicit command overrides the kind default

- **WHEN** an agent uses a `kiro` provider with command `kiro-cli.exe` and null args
- **THEN** spawn uses command `kiro-cli.exe`
- **AND** args still default to `["acp"]`

#### Scenario: Explicit empty args are not replaced by kind defaults

- **WHEN** an agent uses a `cursor` provider with command `agent` and args `[]`
- **THEN** spawn base args are empty before profile skip-permission flags are applied


<!-- @trace
source: ai-provider-entity
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/query/list_brain_profiles.go
  - cmd/rdbms/migrate/files/1795181516_update_agents_table.go
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/providers.go
  - controllers/setup/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - pkg/rdbms/open.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/registry.go
  - services/agent/resolver.go
  - services/events/tables.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/detail.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - cmd/rdbms/migrate/sessions_schema_test.go
  - contract-tests/ai_provider_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/resume_rederive_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/settings/providers_test.go
  - controllers/setup/controller_test.go
  - database/repository/session_test.go
  - database/repository/settings_agents_test.go
  - database/repository/settings_providers_test.go
  - database/repository/settings_test.go
  - database/repository/todo_integrity_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - pkg/rdbms/open_log_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/events/tables_test.go
  - services/supervisor/supervisor_test.go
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