## 1. 解析與拒絕邊界（紅燈 → 綠燈）

- [x] 1.1 新增失敗測試：`take_close` 只接受無參數 `/close`；缺 `thread_id`（General）與 home thread 必須拒絕且不呼叫 `close_thread`。對應設計「`/close` 無參數，只關目前訊息所在 topic」「拒絕關閉 home thread」，以及需求 `/close refuses General and home threads`、`Operator home thread cannot be closed via /close`。驗證：紅燈。
- [x] 1.2 依設計「解析落在 `commands::take_close`，dispatch 在 `App`」實作 `commands::take_close`／`CLOSE_USAGE`，並在 `App::dispatch_command` 接上關閉 handler：General／home 回錯誤或 usage、不打 Telegram。驗證：1.1 轉綠。

## 2. 關閉順序與 session 刪列（紅燈 → 綠燈）

- [x] 2.1 新增失敗測試：成功 `/close` 依序 cancel（若忙）→ `close_thread` → 清 registry → `delete_session`；之後同一 key 再開為新 session、不得 resume 舊 `acp_session_id`。對應設計「關閉順序：cancel（若忙）→ Telegram close → close_slot → delete_session」，以及需求 `Admin can close the current topic with /close`、`/close cancels a busy turn before closing`、`Closing a topic deletes the persisted session row`、`Topics may be closed through a slash command in the invoking chat`。驗證：紅燈。
- [x] 2.2 實作 `Brain` 關閉 API（cancel-if-busy → `close_slot` + `delete_session`）與 `App` 成功路徑（先 `chat.close_thread`，失敗則不刪列）；`close_thread` 失敗時中止刪列。驗證：2.1 轉綠；`cargo test --lib` 相關測試通過。

## 3. 文件

- [x] 3.1 README（或指令說明處）補上 `/close` 用法：僅 topic 內、關 Telegram topic 並刪 session；home／General 不可用。驗證：文件出現 `/close` 與上述約束。
