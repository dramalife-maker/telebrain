## Why

Brain 透過 MCP 只能 `memory_add`／`memory_remove`，無法就地改正既有長期記憶；要改內容只能刪再建，容易丟 id、也難維持「同一條約定」的延續。桌面設定與 store 已有 in-place update，MCP（與 slash `/remember`）應對齊。

## What Changes

- 新增 MCP tool `memory_update`：依 id 更新 `content`，scope 規則與 `memory_remove` 相同（只能改呼叫當下 chat/thread 自己的列；不能改全域或其他 thread）
- 新增 slash `/remember update <id> <文字>`：可更新 `/remember list` 可見範圍內的列（含全域），規則對齊既有 `remove` 的可見性
- Store 增加帶 viewer-scope 的 update 路徑（或等價檢查），重用既有 trim／長度驗證；不改 `chat_id`／`message_thread_id`
- 成功更新後，對受影響的 live main-chat session 發送靜默通知（對齊 add 的 notify 語意）
- Brain allowlist、permission titles、briefing／tool 說明納入 `memory_update`

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `explicit-long-term-memory`: 為 MCP 與 `/remember` 補上 in-place content update 的需求與情境；延用既有 store／桌面 update 契約

## Impact

- Affected specs: `explicit-long-term-memory`
- Affected code:
  - Modified: `src/db/userdata.rs`, `src/mcp/tools.rs`, `src/commands.rs`, `src/main.rs`, `src/brain.rs`, `README.md`
  - New: (none expected beyond tests colocated with the above)
  - Removed: (none)
