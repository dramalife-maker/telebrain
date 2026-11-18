## Why

把待辦改成「進行中」代表已經開始做，但開始時間常常沒填，行事曆與外部同步就少了這個資訊。運營者希望改成進行中時，若尚未填開始時間就自動填入。

## What Changes

- 待辦狀態變成 `doing` 且 `start_at` 為空時，自動填入當下時間（`YYYY-MM-DD HH:MM`，依 `scheduler.timezone`）。已有開始時間則不動。
- 適用所有改狀態的途徑：控制台 `PATCH /api/todos/{id}`、MCP `mytodo_start`、`mytodo_update` 等，實作在共用的資料層。
- 改回 `open` 時保留已填的開始時間。
- 自動填入的值不受「開始不晚於期限」限制；該限制只適用於明確寫入 `start_at` 的請求。

## Non-Goals

- 不改前端畫面（行事曆讀到的資料自然會帶出開始時間）。
- 不在改回未開始時清除開始時間。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `todo-record`：開始時間在改為進行中時自動填入。

## Impact

- 後端：src/db/userdata.rs（狀態變更）、呼叫端傳入時區（src/settings/handlers.rs、src/mcp/tools.rs）、相關測試。