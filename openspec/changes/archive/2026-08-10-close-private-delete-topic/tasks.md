## 1. 分流與實作（紅燈 → 綠燈）

- [x] 1.1 新增失敗測試：正 `chat_id` 走 delete 路徑、負 `chat_id` 走 close 路徑（helper 或 adapter 可觀測行為）。對應設計「以 chat_id 正負分流 API」，以及需求 `Admin can close the current topic with /close`。驗證：紅燈。
- [x] 1.2 依設計「適配器仍叫 `close_thread`」實作 `TelegramAdapter::close_thread`：私聊 `delete_forum_topic`、其餘 `close_forum_topic`。驗證：1.1 轉綠；`cargo test --lib` 通過。

## 2. 文件

- [x] 2.1 README 註明私聊 `/close` 為 `deleteForumTopic`（刪 topic 與訊息）；超群仍為關閉。驗證：文件出現分流說明。
