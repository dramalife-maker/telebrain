# Go 版 Test_Inbox_Advice_TelegramTodoButton 偶發逾時

- 狀態：觀察中（尚未重現，沒有失敗輸出）
- 症狀：五號在 remove-scheduler-timezone 跑整套契約測試時，這個測試等 `todo_ref` 等了 30 秒逾時，沒有留下失敗輸出；單獨跑會過。
- 現況：harness 現在失敗時會印時間序列，包括使用者更新、假 Bot API 呼叫、假 agent 紀錄和相對毫秒，所以下次再出現就能直接看出卡在哪一步。

## 下次復發時先看

- 時間序列裡按鈕 callback 有沒有送到、有沒有 `answerCallbackQuery`，以及待辦建立（`mytodo` 或 MCP 目的地）是否已經開始。
- 是否和其他背景工作搶同一個大腦 session，或卡在 callback 授權檢查。
- 找到可疑時序後，用延遲注入做出決定性重現再修。
