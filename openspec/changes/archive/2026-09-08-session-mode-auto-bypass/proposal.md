## Why

`SessionMode` 目前只有 `Ask`／`Plan`，無法表達「常駐 brain 用 auto-allow、無人值守路徑用完整跳過權限」；移除全域 bypass 開關後，各 profile 又一律帶 CLI skip 旗標，brain 與排程／followup／classifier 失去可區分的 session 授權語意。

## What Changes

- **BREAKING**：`SessionMode` 改為僅 `Auto` 與 `Bypass`；移除 `Ask`／`Plan`
- 新增 `acp-session-mode`：開 session 呼叫點使用固定預設（brain open／rebuild → `Auto`；scheduler／followup／inbox classifier → `Bypass`）；本 change 不提供 UI／config／指令覆寫
- 修改 `acp-agent-profiles`：各 profile 的 ACP mode id 與 spawn skip-permission argv 改依 `Auto`／`Bypass` 對應；無獨立 Auto 政策的 profile 在 Auto 時沿用 Bypass 規則

## Capabilities

### New Capabilities

- `acp-session-mode`：`SessionMode` 僅 Auto／Bypass，以及各開 session 呼叫點的固定預設

### Modified Capabilities

- `acp-agent-profiles`：mode 對應與 CLI skip-permission spawn 規則改為以 Auto／Bypass 驅動（取代 Ask／Plan 與「一律 skip」）

## Impact

- Affected specs: `acp-session-mode`（新）, `acp-agent-profiles`（修改）
- Affected code:
  - New: （無）
  - Modified: `src/agents/base.rs`, `src/agents/profile.rs`, `src/agents/acp.rs`, `src/agents/profiles/claude_code.rs`, `src/agents/profiles/cursor.rs`, `src/agents/profiles/codex.rs`, `src/agents/profiles/kiro.rs`, `src/brain.rs`, `src/scheduler.rs`, `src/followup.rs`, `src/inbox/classifier.rs`（及既有相關單元測試）
  - Removed: （無）
