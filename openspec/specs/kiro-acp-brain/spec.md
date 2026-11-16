# kiro-acp-brain Specification

## Purpose

TBD - created by archiving change 'enable-kiro-brain'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/agents/profiles/kiro.rs`（Kiro profile）、
`src/brain.rs`（`switch_agent`、MCP title 白名單）、`src/config.rs`（`brain.agent`
設成 `kiro`）、`src/mcp/tools.rs`（個人待辦工具維持 `mytodo_*` 前綴）。文件說明見
根目錄 `README.md`「加 Kiro CLI 當 worker／大腦」一節。

## Requirements

### Requirement: Kiro catalog agent can serve as the resident brain

Operators SHALL be able to set `brain.agent` to an enabled agents-catalog entry whose `profile` is `kiro`. Telebrain SHALL open the resident brain ACP session with that backend using the existing Kiro profile behavior (no authenticate RPC, mode mapping, load_session resume) and SHALL inject the same HTTP MCP server list the Claude Code brain receives (telebrain MCP, plus notion-reporter when configured).

#### Scenario: Brain agent points at an enabled Kiro catalog entry

- **WHEN** config sets `brain.agent` to an enabled agent with `profile: kiro` and a runnable Kiro CLI command
- **THEN** telebrain startup SHALL build a brain backend for that agent and SHALL open a resident session that includes the telebrain MCP server reference

#### Scenario: Disabled Kiro catalog entry cannot be brain

- **WHEN** `brain.agent` names a Kiro catalog entry with `enabled: false`
- **THEN** config loading SHALL fail before a brain session is opened


<!-- @trace
source: enable-kiro-brain
updated: 2026-08-05
code:
  - AGENTS.md
  - config.example.yaml
  - src/telebrain/agents/acp.py
  - src/telebrain/mcp/tools.py
  - scripts/spike_cursor_brain.py
  - src/telebrain/brain.py
  - README.md
  - src/telebrain/db/schema.sql
  - scripts/spike_kiro_brain.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_acp.py
  - tests/test_config.py
  - tests/test_brain.py
-->

---
### Requirement: Brain permission gate accepts Kiro MCP tool titles and empty kind

When the resident brain receives a permission ask whose title identifies an allowlisted telebrain or notion-reporter tool, the gate SHALL allow the ask even if `kind` is empty or is the MCP-tool kind. Allowlisted title forms SHALL include at least the Claude Code form, the Cursor form, and the Kiro form `Running: @<server>/<tool>` for the same server and tool names. Unknown titles SHALL be denied when they are not covered by the non-MCP bypass path.

#### Scenario: Kiro-form telebrain tool title with empty kind is allowed

- **WHEN** the brain gate evaluates a permission ask with kind equal to the empty string and title `Running: @telebrain/project_list`
- **THEN** the gate SHALL allow the ask

##### Example: allowlisted Kiro and regression titles

| kind | title | decision |
| ---- | ----- | -------- |
| `` | `Running: @telebrain/project_list` | allow |
| `other` | `Running: @telebrain/project_list` | allow |
| `other` | `mcp__telebrain__project_list` | allow |
| `other` | `telebrain-project_list: project_list` | allow |
| `other` | `Running: @telebrain/mytodo_list` | allow |
| `other` | `mcp__evil__project_list` | deny |
| `` | `Running: @telebrain/unknown` | deny |

#### Scenario: Non-allowlisted titles remain subject to existing deny or bypass rules

- **WHEN** the brain gate evaluates a permission ask whose title is not in the allowlisted MCP title set
- **THEN** the gate SHALL NOT treat it as an allowlisted MCP tool and SHALL apply the existing non-MCP bypass rules for non-MCP kinds


<!-- @trace
source: enable-kiro-brain
updated: 2026-08-05
code:
  - AGENTS.md
  - config.example.yaml
  - src/telebrain/agents/acp.py
  - src/telebrain/mcp/tools.py
  - scripts/spike_cursor_brain.py
  - src/telebrain/brain.py
  - README.md
  - src/telebrain/db/schema.sql
  - scripts/spike_kiro_brain.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_acp.py
  - tests/test_config.py
  - tests/test_brain.py
-->

---
### Requirement: Windows resolves Kiro CLI command without forcing a missing .cmd suffix

On Windows, when an agent command has no file extension, telebrain SHALL NOT force a `.cmd` suffix that prevents spawning a CLI that only ships as `.exe` (such as `kiro-cli`). Existing commands that already rely on a `.cmd` shim (such as `agent`) SHALL continue to resolve to their `.cmd` form when that shim is the intended Windows entry point.

#### Scenario: Bare kiro-cli command is spawnable on Windows

- **WHEN** the ACP backend resolves command `kiro-cli` on Windows
- **THEN** the resolved command SHALL be one that can spawn the installed Kiro CLI (not a non-existent `kiro-cli.cmd` path that is forced regardless of availability)


<!-- @trace
source: enable-kiro-brain
updated: 2026-08-05
code:
  - AGENTS.md
  - config.example.yaml
  - src/telebrain/agents/acp.py
  - src/telebrain/mcp/tools.py
  - scripts/spike_cursor_brain.py
  - src/telebrain/brain.py
  - README.md
  - src/telebrain/db/schema.sql
  - scripts/spike_kiro_brain.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_acp.py
  - tests/test_config.py
  - tests/test_brain.py
-->

---
### Requirement: Personal todo MCP tools use the mytodo prefix

Telebrain SHALL expose personal-todo MCP tools under the names `mytodo_add`, `mytodo_list`, `mytodo_start`, `mytodo_complete`, and `mytodo_cancel`. `mytodo_list` SHALL list todos with status `open` and `doing` by default and each row SHALL show its status. `mytodo_start` SHALL set a todo to `doing`. It SHALL NOT register MCP tools named `todo_add`, `todo_list`, `todo_complete`, or `todo_cancel`. Brain briefing text and permission allowlists SHALL use the `mytodo_*` names.

#### Scenario: MCP tool list uses mytodo names only

- **WHEN** a client lists tools on the telebrain MCP server
- **THEN** the list SHALL include `mytodo_list` and SHALL NOT include `todo_list`

#### Scenario: Legacy todo tool names are absent

- **WHEN** a client attempts to call `todo_add` on the telebrain MCP server
- **THEN** the server SHALL not expose that tool name

#### Scenario: Started todo stays in the default list

- **WHEN** a client calls `mytodo_start` for a todo and then `mytodo_list` without a status
- **THEN** the list includes that todo marked `doing`


<!-- @trace
source: console-overview-calendar
updated: 2026-11-07
code:
  - src/db/schema.sql
  - src/db/userdata.rs
  - src/static/index.html
  - src/static/js/shell/status.js
  - src/static/js/planning/overview.js
  - src/db/store.rs
  - src/static/css/pages.css
  - src/static/js/shell/nav.js
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/static/css/tokens.css
  - src/settings/tests.rs
  - docs/design/implementation-gap.md
  - scripts/test-control-panel.cjs
  - src/static/js/planning/calendar.js
  - src/static/js/planning/date.js
  - docs/design/frontend.md
  - src/static/js/planning/todos.js
-->

---
### Requirement: Documentation states Kiro can be the brain

`config.example.yaml` and README SHALL document that an operator can set `brain.agent` to a Kiro catalog key after installing and logging in to Kiro CLI, that telebrain MCP tools are injected into that brain session, and that personal todo tools are named `mytodo_*`. They SHALL NOT state that brain-on-Kiro is unsupported in this change.

#### Scenario: Example config documents Kiro as a brain option

- **WHEN** an operator reads `config.example.yaml` and the Kiro section of README
- **THEN** they find instructions for using Kiro as `brain.agent` and references to `mytodo_*` rather than unsupported-brain wording

<!-- @trace
source: enable-kiro-brain
updated: 2026-08-05
code:
  - AGENTS.md
  - config.example.yaml
  - src/telebrain/agents/acp.py
  - src/telebrain/mcp/tools.py
  - scripts/spike_cursor_brain.py
  - src/telebrain/brain.py
  - README.md
  - src/telebrain/db/schema.sql
  - scripts/spike_kiro_brain.py
tests:
  - tests/test_mcp_tools.py
  - tests/test_acp.py
  - tests/test_config.py
  - tests/test_brain.py
-->