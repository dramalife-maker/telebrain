## Why

全域 `/bypass` 與排程固定 bypass 目前只讓 telebrain 的 `PermissionGate` 自動回 ALLOW。Agent CLI 自己的授權層（Cursor Auto-review、Claude permission mode、Codex／Kiro 工具信任）仍可能擋住 MCP 與工具，使用者會看到「已開 bypass 卻還在被拒」。各家跳過授權的旗標不同，必須由 profile 在 spawn 時下對。

## What Changes

- 各 ACP profile 在 spawn argv 注入該 CLI 的跳過授權旗標（對照表見 design）
- `OpenSessionOptions` 帶入「本 session 是否要跳過 agent 端授權」；brain 讀全域 bypass、排程 agent 觸發固定為 true
- Claude／Cursor：僅在跳過為 true 時加旗標；Codex／Kiro：一律加（與既有產品對照一致）
- telebrain PermissionGate 的 bypass 行為不變；本 change 補的是 agent 行程端

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `permission-bypass-mode`: bypass／排程 bypass 時，新開的 agent session 必須帶上 profile 對應的 CLI 跳過授權旗標
- `acp-agent-profiles`: profile 擁有 spawn 時的跳過授權 argv 規則（含 always vs bypass-gated）

## Impact

- Affected specs: `permission-bypass-mode`, `acp-agent-profiles`
- Affected code:
  - New: （無）
  - Modified: `src/agents/profile.rs`, `src/agents/profiles/claude_code.rs`, `src/agents/profiles/cursor.rs`, `src/agents/profiles/kiro.rs`, `src/agents/profiles/codex.rs`, `src/agents/base.rs`, `src/agents/acp.rs`, `src/brain.rs`, `src/scheduler.rs`（及既有 profile／acp 測試）
  - Removed: （無）
