## Why

關閉前摘要（A）只延續短期脈絡；偏好、約束與口頭約定需要可審查、可覆寫的長期事實層。使用者與大腦都要能明確寫入，且絕不靠記錄每一則訊息。

## What Changes

- 新增全域長期記憶儲存（與 `sessions.summary` 分離）
- 使用者可用 `/remember` 新增／列出／刪除
- 大腦可用 MCP `memory_add`／`memory_list`／`memory_remove` 明確寫入或查詢
- 一般對話新建底層 session 時，在開場序列注入目前記憶清單
- 更新 briefing／工具白名單，讓大腦知道何時用記憶工具

## Capabilities

### New Capabilities

- `explicit-long-term-memory`: 明確長期記憶的儲存、slash／MCP 介面、以及一般對話新 session 注入

### Modified Capabilities

- （none）

## Impact

- Affected specs: `explicit-long-term-memory`（新）
- Affected code:
  - Modified: `src/db/schema.sql`, `src/db/userdata.rs`, `src/mcp/tools.rs`, `src/brain.rs`, `src/commands.rs`, `src/main.rs`, `README.md`
  - New: （無必要獨立 crate；記憶 CRUD 掛在 userdata + MCP／commands）
  - Removed: （無）
- Related parked change: `session-reset-summary`（A，短期摘要；本 change 不合併、不取代）
