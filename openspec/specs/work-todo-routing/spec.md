# work-todo-routing Specification

## Purpose

TBD - created by archiving change 'route-work-todos-to-notion'. Update Purpose after archive.

## Rust 對應

**尚未實作。** Notion MCP 整合（`notion_reporter`）是 Rust 重寫已知的落差之一——
`src/brain.rs` 的 `notion_mcp` 欄位固定 `None`，`mcp/tools.rs` 沒有對應的工作/個人
待辦分流邏輯。見根目錄 `README.md`「現況」一節的已知落差清單。

## Requirements

### Requirement: Work items are routed to notion-reporter

When the brain determines a user request describes a work or company matter (e.g. references a company, project, colleague, meeting, deployment, or client), and `notion-reporter` is enabled, the brain SHALL call the `notion-reporter` `create_task` tool to record it, instead of writing to the local `todos` table.

#### Scenario: User states a work task

- **WHEN** the user sends a message describing a work-related task (e.g. "明天要跟客戶開會，幫我記一下")
- **AND** `notion-reporter` is enabled
- **THEN** the brain SHALL call `notion-reporter`'s `create_task` tool with the task content
- **THEN** the brain SHALL NOT call `mytodo_add` for the same content


<!-- @trace
source: route-work-todos-to-notion
updated: 2026-08-03
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/__main__.py
  - src/telebrain/config.py
  - src/telebrain/notion_reporter.py
tests:
  - tests/test_notion_reporter_config.py
  - tests/test_brain.py
  - tests/test_notion_reporter_resolve.py
-->

---
### Requirement: Personal reminders are routed to the local todo tool

When the brain determines a user request describes a personal, non-work matter, the brain SHALL call the existing `mytodo_add` tool to write it into the local `todos` table.

#### Scenario: User states a personal reminder

- **WHEN** the user sends a message describing a personal reminder (e.g. "幫我記一下要買牛奶")
- **THEN** the brain SHALL call `mytodo_add` with the reminder content
- **THEN** the brain SHALL NOT call `notion-reporter`'s `create_task` for the same content


<!-- @trace
source: route-work-todos-to-notion
updated: 2026-08-03
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/__main__.py
  - src/telebrain/config.py
  - src/telebrain/notion_reporter.py
tests:
  - tests/test_notion_reporter_config.py
  - tests/test_brain.py
  - tests/test_notion_reporter_resolve.py
-->

---
### Requirement: Ambiguous classification is resolved by asking the user

When the brain cannot confidently classify a request as work or personal, the brain SHALL ask the user for clarification before calling either `create_task` or `mytodo_add`.

#### Scenario: Ambiguous request

- **WHEN** the user sends a message whose work/personal category is not clear from context
- **THEN** the brain SHALL ask the user which list to record it in
- **THEN** the brain SHALL NOT guess by calling `create_task` or `mytodo_add` before receiving clarification


<!-- @trace
source: route-work-todos-to-notion
updated: 2026-08-03
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/__main__.py
  - src/telebrain/config.py
  - src/telebrain/notion_reporter.py
tests:
  - tests/test_notion_reporter_config.py
  - tests/test_brain.py
  - tests/test_notion_reporter_resolve.py
-->

---
### Requirement: notion-reporter credentials resolve from Claude Code user MCP with optional project override

The system SHALL resolve `notion-reporter` credentials in this order and SHALL enable integration only when a complete URL and Bearer token are obtained:

1. Project configuration `notion_reporter.url` and `notion_reporter.token` when both are present and non-empty after strip
2. Otherwise the Claude Code user-scope entry `mcpServers["notion-reporter"]` in Claude JSON (see path rules below), when `type` is `http` or `streamable-http`, `url` is non-empty after strip, and `headers.Authorization` (header name case-insensitive) yields a non-empty Bearer token

Claude JSON path candidates SHALL be tried in order, using the first existing readable file: `(CLAUDE_CONFIG_DIR)/.claude.json` when `CLAUDE_CONFIG_DIR` is set; parent-of-`CLAUDE_CONFIG_DIR` `/.claude.json` when `CLAUDE_CONFIG_DIR` is set and its final path segment is `.claude`; then the user home `/.claude.json`.

When no complete credentials resolve, the system SHALL behave as before this change: only the local `mytodo_add` tool is available for reminders, and the brain SHALL NOT reference `notion-reporter` in its briefing or tool whitelist. Resolution failure (missing file, invalid JSON, wrong transport, missing Authorization) SHALL NOT raise a configuration error that blocks startup.

#### Scenario: Credentials from Claude Code user MCP

- **WHEN** project `notion_reporter` is absent or incomplete
- **AND** Claude JSON contains a valid HTTP `mcpServers.notion-reporter` entry with Bearer Authorization
- **THEN** the ACP session SHALL be opened with two `McpServerRef` entries: the local telebrain MCP server and `notion-reporter`
- **THEN** the brain's tool whitelist SHALL include the `notion-reporter` tools listed in the "Whitelisted notion-reporter tools" requirement

#### Scenario: Project configuration overrides Claude Code user MCP

- **WHEN** project `notion_reporter.url` and `notion_reporter.token` are both set and non-empty
- **AND** Claude JSON also contains a `notion-reporter` entry with a different URL
- **THEN** the mounted `notion-reporter` `McpServerRef` SHALL use the project URL and token

#### Scenario: notion-reporter is not available

- **WHEN** project `notion_reporter` is incomplete or absent
- **AND** Claude JSON is missing, unreadable, invalid, or lacks a resolvable HTTP `notion-reporter` entry
- **THEN** the ACP session SHALL be opened with only the local telebrain `McpServerRef`
- **THEN** the brain's tool whitelist SHALL NOT include any `notion-reporter` tool
- **THEN** the system SHALL start successfully without raising a configuration error


<!-- @trace
source: route-work-todos-to-notion
updated: 2026-08-03
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/__main__.py
  - src/telebrain/config.py
  - src/telebrain/notion_reporter.py
tests:
  - tests/test_notion_reporter_config.py
  - tests/test_brain.py
  - tests/test_notion_reporter_resolve.py
-->

---
### Requirement: Whitelisted notion-reporter tools

The brain's tool whitelist SHALL grant access to exactly these `notion-reporter` tools when enabled: `create_task`, `query_tasks`, `query_tasks_by_status`, `get_status_options`, and `list_projects`. Any other `notion-reporter` tool (including `update_task` and `get_task`) SHALL remain blocked.

#### Scenario: Brain attempts a non-whitelisted notion-reporter tool

- **WHEN** the brain attempts to call a `notion-reporter` tool not in the whitelist (e.g. `update_task`)
- **THEN** the call SHALL be blocked by the existing tool-gating mechanism
- **THEN** the blocked attempt SHALL be handled the same way as an existing non-whitelisted telebrain tool call

<!-- @trace
source: route-work-todos-to-notion
updated: 2026-08-03
code:
  - src/telebrain/brain.py
  - config.example.yaml
  - src/telebrain/__main__.py
  - src/telebrain/config.py
  - src/telebrain/notion_reporter.py
tests:
  - tests/test_notion_reporter_config.py
  - tests/test_brain.py
  - tests/test_notion_reporter_resolve.py
-->