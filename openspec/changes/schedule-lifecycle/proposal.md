## Why

排程只能「進行中」或「已結束」：想暫時停掉一個排程只能取消後重建，也看不出上次有沒有成功。控制台的排程頁（`console-schedules`）需要暫停、恢復、刪除，以及上次執行時間與失敗原因，這些都要先有後端支援。

## What Changes

- **暫停與恢復**：新增 `paused_at` 欄位。暫停中的排程不會觸發、不出現在行事曆與總覽；恢復時從現在往後算下一次，不補跑錯過的時間。一次性排程若原定時間已過，必須先改時間才能恢復。
- **上次執行紀錄**：新增 `last_run_at`、`last_result`（`ok`、`failed`、`skipped`）、`last_error`，由排程器在每次觸發與手動執行後寫入。失敗仍照舊通知聊天。
- **刪除**：新增 `DELETE /api/schedules/{id}`，從資料庫移除。大腦的 `schedule_remove` 維持標成已結束。
- **API**：`GET /api/schedules` 與 `GET /api/schedules/{id}` 回傳上述欄位；`status` 篩選支援 `active`、`paused`、`failed`、`done`；新增 `POST /api/schedules/{id}/pause` 與 `/resume`。
- **大腦**：新增 MCP 工具 `schedule_pause`、`schedule_resume`；`schedule_list` 與 `schedule_get` 顯示暫停與上次執行狀態。
- 不新增前端畫面（由 `console-schedules` 處理）。

## Non-Goals (optional)

範圍排除記錄在 `design.md`。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `schedule-management`：新增暫停狀態、上次執行紀錄、刪除；修改「不持久化執行紀錄」與「生命週期狀態」的需求。
- `daily-planning`：行事曆 API 不列出暫停中的排程。

## Impact

- 資料：`schedules` 新增 4 個欄位（`ensure_column`，不重建資料表）
- 後端：`src/db/schema.sql`、`src/db/store.rs`、`src/db/userdata.rs`、`src/scheduler.rs`、`src/settings/handlers.rs`、`src/mcp/tools.rs`
- 測試：上述模組的測試、`src/settings/tests.rs`
- 文件：`docs/design/implementation-gap.md`
