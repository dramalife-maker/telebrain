## Why

收件匣建議送到主場話題後，使用者在 Telegram 回覆建議時，大腦會在日常 session 中帶著建議內容回答，但討論沒有被記錄，無法知道哪些訊息屬於哪個建議；大腦想修改回覆草稿或某個待釐清問題已有答案時，也沒有結構化的管道。控制台的建議討論面板（後續 `inbox-advice-thread-console`）需要讀取這串討論、從網頁送訊息進同一串，並看到大腦提議的新草稿。

## What Changes

- 新增 `inbox_advice_messages` 表：記錄每則屬於建議討論的訊息（建議 id、角色 user／brain、文字、來源 telegram／console、Telegram 訊息 id、時間）。
- 討論範圍以回覆鏈判定：回覆建議訊息、或回覆已在討論中的訊息的使用者訊息，以及大腦對這些訊息的回答。大腦回答這類訊息時，佔位訊息以 Telegram「回覆」觸發它的那則訊息送出，延續回覆鏈。
- 新增 MCP 工具 `inbox_advice_propose`（新草稿可選、已回答的問題序號與答案）與 `inbox_advice_adopt_draft`；建議記錄最新一份待處理的草稿提議與已回答問題。
- 新增設定 API：
  - `GET /api/inbox/advice/{id}/thread`：討論訊息、待處理的草稿提議、已回答問題、大腦是否處理中。
  - `POST /api/inbox/advice/{id}/messages`：bot 在主場話題發一則 `（控制台）<文字>` 並回覆討論的最後一則，再交給大腦日常 session 處理。
  - `POST /api/inbox/advice/{id}/proposal/adopt`、`/discard`。

## Non-Goals (optional)

- 控制台面板（`inbox-advice-thread-console`）。
- 補記本變更上線前的討論。
- 獨立於日常 session 的建議專屬 session。
- 從 Telegram 用按鈕採用提議（改由對大腦說明，大腦呼叫 `inbox_advice_adopt_draft`）。
- 編輯或刪除已記錄的討論訊息。

## Capabilities

### New Capabilities

- `inbox-advice-thread`: 建議討論的記錄、回覆鏈判定、草稿提議工具與討論 API。

### Modified Capabilities

（無）

## Impact

- Affected specs: `inbox-advice-thread`（新）
- Affected code:
  - Modified: src/db/schema.sql、src/db/store.rs（新表與 `inbox_advice_batches` 新欄位）
  - New: src/inbox/advice_thread.rs（討論記錄、回覆鏈查找、提議與已回答狀態）
  - Modified: src/brain.rs（`resolve_advice_note` 判定回覆鏈並記錄使用者訊息；討論回答以回覆送出並記錄）
  - Modified: src/mcp/tools.rs（兩個新工具）
  - Modified: src/main.rs、src/settings/handlers.rs、src/settings/state.rs、src/settings/tests.rs（API 與網頁送出注入）
  - Modified: docs/design/implementation-gap.md
- 資料庫遷移：新增表與欄位；上線前備份 `telebrain.db`。
