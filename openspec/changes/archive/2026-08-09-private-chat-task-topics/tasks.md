## 1. Preflight 私聊分類

- [x] 1.1 新增失敗測試：Non-forum group_id passes startup preflight with a warning — 私聊 + `has_topics_enabled` 不發「無法開任務 topic」警告；私聊未開 topics 仍 warn；forum 硬檢查不變。驗證：紅燈。
- [x] 1.2 實作以 getMe.has_topics_enabled 區分私聊能力（設計決策「以 getMe.has_topics_enabled 區分私聊能力」），擴充 `ForumCheck`／`preflight`。驗證：1.1 轉綠。

## 2. /task 文案與文件

- [x] 2.1 調整 Operator-facing /task copy is chat-neutral 與 Private chat with bot topics mode can open /task topics：`TASK_USAGE`、成功確認、briefing／README／example；指向 `scripts/spike_private_chat_topics.ps1`。驗證：字串斷言或內容審查；涵蓋 New topics are opened only through a slash command, scoped to the invoking chat、/task auto-executes the original description in the newly opened session。
- [x] 2.2 確認 `/task` 實作以既有 open_thread 為準（設計決策），無另闢私聊 API。驗證：程式審查 + `cargo test`。
