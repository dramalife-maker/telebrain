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

Each profile SHALL declare: whether `authenticate` runs after `initialize` (and which method id), how `Auto` and `Bypass` map to ACP mode ids, and which resume RPC to call (`resume_session` vs the Cursor `session/load` equivalent exposed by the SDK). When a profile has no distinct Auto ACP mode id, its Auto mapping SHALL use the same mode id as Bypass. The backend SHALL NOT hard-code Claude-only values outside the Claude profile.

#### Scenario: Cursor profile authenticates before new session

- **WHEN** a session is opened with the Cursor profile and the agent advertises `cursor_login`
- **THEN** the backend calls authenticate with method id `cursor_login` before `session/new` (or equivalent)

#### Scenario: Claude profile does not call authenticate

- **WHEN** a session is opened with the Claude Code profile
- **THEN** the backend does not call authenticate after initialize


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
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

Each agent profile SHALL build spawn argv from the configured base args and the requested `SessionMode`. For `Bypass`, Claude Code SHALL ensure `--permission-mode bypassPermissions`, Cursor SHALL ensure `--force`, and Codex SHALL ensure `--yolo`. For `Auto`, each profile SHALL apply its own Auto spawn policy; when the profile has no distinct Auto CLI behavior, it SHALL use the same skip-permission argv rules as `Bypass`. If the configured base args already contain the same flag tokens, the profile SHALL NOT duplicate them. Antigravity is out of scope until a profile exists.

#### Scenario: Bypass adds Codex yolo

- **WHEN** a Codex profile session is spawned with `SessionMode::Bypass`
- **THEN** the argv includes `--yolo`

#### Scenario: Duplicate flags are not appended twice

- **WHEN** the configured base args already include a profile's skip-permission flag token and mode is `Bypass`
- **THEN** spawn argv still contains that token only once

##### Example: Codex base already skips permissions

- **GIVEN** Codex base args are `["--yolo"]`
- **WHEN** spawn argv is built for `Bypass`
- **THEN** `--yolo` appears exactly once in the argv

#### Scenario: Profile without distinct Auto matches Bypass spawn

- **WHEN** a profile has no distinct Auto CLI policy and a session is spawned with `SessionMode::Auto`
- **THEN** the skip-permission portion of argv matches that profile's `Bypass` spawn rules


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: Profile owns default command and base args

Each known kind SHALL declare a default spawn command and default base args. When a provider's command is empty, spawn SHALL use that kind's default command. When a provider's args are null, spawn SHALL use that kind's default base args. When a provider's args are set, including an empty list, spawn SHALL use them. When a provider's command is non-empty, spawn SHALL use that command. Windows path resolution for `.cmd` / `.exe` SHALL still apply to the resolved command string.

#### Scenario: Empty command and null args use kind defaults

- **WHEN** an agent uses a `cursor` provider with empty command and null args
- **THEN** spawn uses command `agent` and base args `["acp"]`

##### Example: kind defaults

| kind | default command | default args |
| --- | --- | --- |
| claude-code | claude-agent-acp | ["--allowedTools", "mcp__*"] |
| cursor | agent | ["acp"] |
| codex | codex | [] |
| agy | agy | ["acp"] |

#### Scenario: Explicit command overrides the kind default

- **WHEN** an agent uses a `cursor` provider with command `agent.exe` and null args
- **THEN** spawn uses command `agent.exe`
- **AND** args still default to `["acp"]`

#### Scenario: Explicit empty args are not replaced by kind defaults

- **WHEN** an agent uses a `cursor` provider with command `agent` and args `[]`
- **THEN** spawn base args are empty before profile skip-permission flags are applied


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: Profile owns model list

Each known agent profile SHALL expose a model list. Profiles that have a non-interactive vendor CLI list command SHALL spawn that command using the given command binary and parse model ids from its output. The Claude Code profile SHALL NOT spawn a CLI to list models; its list SHALL come from the seeder catalog. A parse or spawn failure SHALL return an error to the caller and SHALL NOT invent a list.

#### Scenario: Claude Code does not spawn a list CLI

- **WHEN** `list_models` runs for the claude-code profile
- **THEN** the implementation does not require a vendor `model list` subprocess to succeed
- **AND** the returned ids include the seeder ids such as `haiku` and `opus`

<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->