# hybrid-user-mcp Specification

## Purpose

TBD - created by archiving change 'schedule-hybrid-user-mcp'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/scheduler.rs`（`ScheduleGate`：`kind == "other"` 一律
放行，不解析使用者 MCP 設定檔）、`src/brain.rs`（一般對話走 app wiring 帶入的
`McpServerRef`，同一份設定用於常駐大腦與排程）。

## Requirements

### Requirement: User MCP strategy is always hybrid

For scheduled agent sessions and for followup short-lived agent sessions, telebrain SHALL use a hybrid MCP strategy: telebrain SHALL NOT prevent the agent process from loading its own user-scope MCP configuration, AND telebrain SHALL attach the telebrain built-in MCP server via ACP `mcp_servers` so tools such as `mytodo_*`, `schedule_*`, and `followup_*` are available when those tools are registered. Telebrain SHALL NOT expose a configuration switch that selects pure-native or pure-inject modes. Telebrain SHALL NOT resolve or re-inject the operator's full user-scope MCP list as the inject payload for this strategy.

#### Scenario: Hybrid attach is telebrain only for scheduled agents

- **WHEN** a caller builds the hybrid inject list for a scheduled agent session
- **THEN** the list contains the telebrain built-in MCP server reference and does not contain servers copied from the operator's Cursor or Claude user MCP config files

#### Scenario: Hybrid attach is telebrain only for followup agents

- **WHEN** a caller builds the hybrid inject list for a due followup agent session
- **THEN** the list contains the telebrain built-in MCP server reference and does not contain servers copied from the operator's Cursor or Claude user MCP config files

#### Scenario: Attaching telebrain does not imply replacing user MCP

- **WHEN** an ACP session is opened with `mcp_servers` set to the telebrain built-in server only
- **THEN** telebrain treats that argument as an additive attach for the telebrain tools (per verified Cursor and Claude ACP merge behavior) and does not implement a user-MCP wipe as part of this strategy

<!-- @trace
source: async-mcp-followup
updated: 2026-09-08
code:
  - src/chat/rich_message.rs
  - src/followup.rs
  - src/placeholder_status.rs
  - src/inbox/runtime.rs
  - src/agents/acp.rs
  - src/bin/acp_shim.rs
  - src/inbox/record.rs
  - src/logging.rs
  - src/inbox/confirm.rs
  - src/permissions.rs
  - src/telegram_user/session_store.rs
  - src/mcp/tools.rs
  - tauri.conf.json
  - src/projects.rs
  - Cargo.toml
  - src/mcp/relay.rs
  - src/inbox/digest.rs
  - src/telegram_user/receive.rs
  - src/inbox/candidates.rs
  - src/inbox/mention.rs
  - src/inbox/summary.rs
  - src/settings/handlers.rs
  - src/telegram_user/grammers_login.rs
  - src/db/schema.sql
  - src/brain.rs
  - src/lib.rs
  - src/inbox/names.rs
  - src/settings/state.rs
  - src/inbox/schedule.rs
  - src/inbox/mod.rs
  - examples/mcp_smoke.rs
  - src/inbox/store.rs
  - src/inbox/gate.rs
  - src/db/userdata.rs
  - src/settings/tests.rs
  - src/agents/profiles/kiro.rs
  - src/inbox/capture.rs
  - src/db/settings.rs
  - src/telegram_user/auth.rs
  - src/telegram_user/mod.rs
  - src/agents/profiles/claude_code.rs
  - src/inbox/classifier.rs
  - src/agents/profiles/cursor.rs
  - src/agents/profiles/codex.rs
  - src/main.rs
  - src/chat/telegram.rs
  - src/inbox/pipeline.rs
  - src/db/store.rs
  - CHANGELOG.md
  - src/scheduler.rs
  - src/mcp/server.rs
-->