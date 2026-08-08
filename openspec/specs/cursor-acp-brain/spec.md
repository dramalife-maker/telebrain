# cursor-acp-brain Specification

## Purpose

TBD - created by archiving change 'enable-cursor-brain'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/agents/profiles/cursor.rs`（Cursor profile）、
`src/brain.rs`（`switch_agent`、`GlobalGate`/`ProjectGate` 的 MCP title 白名單）、
`src/config.rs`（`brain.agent` 設成 `cursor`）。文件說明見根目錄 `README.md`
「加 Cursor CLI 當 worker」一節。

## Requirements

### Requirement: Cursor catalog agent can serve as the resident brain

Operators SHALL be able to set `brain.agent` to an enabled agents-catalog entry whose `profile` is `cursor`. Telebrain SHALL open the resident brain ACP session with that backend using the existing Cursor profile behavior (authenticate, mode mapping, resume kind) and SHALL inject the same HTTP MCP server list the Claude Code brain receives (telebrain MCP, plus notion-reporter when configured).

#### Scenario: Brain agent points at an enabled Cursor catalog entry

- **WHEN** config sets `brain.agent` to an enabled agent with `profile: cursor` and a valid Cursor CLI command
- **THEN** telebrain startup SHALL build a brain backend for that agent and SHALL open a resident session that includes the telebrain MCP server reference

#### Scenario: Disabled Cursor catalog entry cannot be brain

- **WHEN** `brain.agent` names a Cursor catalog entry with `enabled: false`
- **THEN** config loading SHALL fail before a brain session is opened


<!-- @trace
source: enable-cursor-brain
updated: 2026-08-05
code:
  - README.md
  - src/telebrain/mcp/tools.py
  - scripts/spike_cursor_brain.py
  - src/telebrain/brain.py
  - config.example.yaml
tests:
  - tests/test_brain.py
  - tests/test_config.py
-->

---
### Requirement: Brain permission gate accepts Cursor MCP tool titles

When the resident brain receives a permission ask with `kind` equal to the MCP-tool kind, the gate SHALL allow the ask if the tool identity matches an allowlisted telebrain or notion-reporter tool, regardless of whether the agent reports the Claude Code title form `mcp__<server>__<tool>` or the Cursor title form `<server>-<tool>: <tool>` (for the same server and tool names). Unknown titles SHALL be denied.

#### Scenario: Cursor-form telebrain tool title is allowed

- **WHEN** the brain gate evaluates a permission ask with kind `other` and title `telebrain-mytodo_list: mytodo_list`
- **THEN** the gate SHALL allow the ask

##### Example: allowlisted Cursor titles

| title | decision |
| ----- | -------- |
| `telebrain-mytodo_list: mytodo_list` | allow |
| `mcp__telebrain__mytodo_list` | allow |
| `telebrain-dispatch: dispatch` | allow |
| `mcp__evil__mytodo_list` | deny |
| `telebrain-unknown: unknown` | deny |

#### Scenario: Non-allowlisted MCP title remains denied

- **WHEN** the brain gate evaluates a permission ask with kind `other` and a title that does not match any allowlisted server/tool identity in either title form
- **THEN** the gate SHALL deny the ask


<!-- @trace
source: enable-cursor-brain
updated: 2026-08-05
code:
  - README.md
  - src/telebrain/mcp/tools.py
  - scripts/spike_cursor_brain.py
  - src/telebrain/brain.py
  - config.example.yaml
tests:
  - tests/test_brain.py
  - tests/test_config.py
-->

---
### Requirement: Documentation states Cursor can be the brain

`config.example.yaml` and README SHALL document that an operator can set `brain.agent` to a Cursor catalog key after installing and logging in to Cursor CLI, that telebrain MCP tools are injected into that brain session, and that Cursor blocking extensions remain auto-declined. They SHALL NOT state that brain-on-Cursor is unsupported in this change.

#### Scenario: Example config documents Cursor as a brain option

- **WHEN** an operator reads `config.example.yaml` and the Cursor section of README
- **THEN** they find instructions for using Cursor as `brain.agent` and do not find a statement that brain remains non-Cursor-only

<!-- @trace
source: enable-cursor-brain
updated: 2026-08-05
code:
  - README.md
  - src/telebrain/mcp/tools.py
  - scripts/spike_cursor_brain.py
  - src/telebrain/brain.py
  - config.example.yaml
tests:
  - tests/test_brain.py
  - tests/test_config.py
-->