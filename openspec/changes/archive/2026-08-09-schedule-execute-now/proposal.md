## Why

使用者／大腦有時需要「現在立刻跑一次」既有排程（試跑或臨時催一次），又不想改動原定 `next_run` 或把 once 標成 done。現有 schedule MCP 只有增刪改查，沒有強制執行入口。

## What Changes

- 新增 MCP 工具 `schedule_execute`（參數 `schedule_id`）
- 僅對 `status=active` 的排程生效
- 執行路徑與排程器觸發相同（`static` 送原文／`agent` 開全新 session、Schedule 權限、結果／失敗送到綁定 chat／thread）
- **不**推進 `next_run`、**不**因 once 標 done（多跑一次，不兌現到期）
- 工具回傳短結果；長內容仍走排程通知路徑
- 納入大腦工具白名單與 briefing（如需要）

## Capabilities

### New Capabilities

- （none — 行為掛在既有 schedule-management）

### Modified Capabilities

- `schedule-management`: 新增強制立即執行一次、且不改動排程生命週期狀態的要求

## Impact

- Affected specs: `schedule-management`
- Affected code:
  - Modified: `src/scheduler.rs`, `src/mcp/tools.rs`, `src/main.rs`, `README.md`（若現況／用法有提排程工具）
  - New: （無必要新 crate；`Scheduler` 暴露立即執行入口供 MCP 呼叫）
  - Removed: （無）
