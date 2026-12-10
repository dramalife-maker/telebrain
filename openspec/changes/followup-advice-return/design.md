## Context

- followup 建立：`FollowupTools.Add`（services/mcp/followup_tools.go:72）。呼叫者的 run 由 token 決定，建議討論的 run 是 `Run{Discussion: true}`（services/mcp/runs.go:72-75），目前不帶建議 id；討論 token 由 `Discussion.mcpServers`（services/conversation）在每輪 `BeginDiscussion()` 取得，該處知道是哪張建議（services/brain/advice.go:91-182 開建議 session）。
- followup 完成交付：`Brain.Deliver(chatID, threadID)` → `drainFollowups` 依聊天與 thread 找主對話 slot（services/brain/followup.go:31-69）；建議討論 session 是另一組（`openAdviceSession`、`AdviceSessionStore`）。
- 討論串紀錄：`RecordDiscussionMessage(AdviceDiscussionMessage{AdviceID, Role, Text, Via, ChatID, ThreadID, TelegramMessageID})`（services/inbox/discussion.go:63、advice_reeval.go:454）。
- followup 表：cmd/rdbms/migrate/files/schema.sql:169-186，沒有來源欄位。建議表 `inbox_advice_batches`。
- 短命 agent briefing：services/scheduler/followup.go:249-259 `followupPrompt`，沒提格式。
- 結果送出：有排隊回覆時用 agent 指定的格式（:217-238）；沒有時 `reportFollowup` 以 `chat.FormatPlain` 送結果（:197-198,240-245）。

## Decisions

### 記住來源建議

- migration（dev:dba 2026-12-10 審查通過）：用 cmd/rdbms/migrate/files/helper.go 的 `ensureColumns` 包在 `db.Transaction` 內加 `followups.advice_id INTEGER REFERENCES inbox_advice_batches(id) ON DELETE SET NULL`（等同 `ALTER TABLE followups ADD COLUMN …`），可重跑；寫法參考 1796540000_update_auto_ask_columns.go。不更新 schema.sql（只由初始 migration 使用）。不加索引（表 <50 列，交付以主鍵查）。既有列為 NULL、不回填。回滾靠 migrate 自動備份 `.bak-<version>`。
- 連線已開 `foreign_keys(1)`（pkg/rdbms/open.go:17），刪除建議時 SET NULL 會生效；讀取端仍必須把 NULL 或找不到的建議當成「沒有來源」，不當錯誤。
- migration 測試仿 auto_ask_columns_test.go，必須經 `rdbms.Open` 開暫存 DB（外鍵開啟），涵蓋：欄位存在、重跑無作用、刪除建議後 advice_id 變 NULL。
- `Run` 加 `AdviceID int64`；`BeginDiscussion(adviceID)` 帶入；`FollowupTools.Add` 在 run 為討論時把 `advice_id` 存進 followup。主對話、排程、followup run 建立的維持 NULL。
- `followup_list` 行在有 advice_id 時附 `（來自 A-17）`。

### 結果交回建議討論

- followup 完成（`followup_complete` 成功）且 advice_id 不為 NULL、建議仍存在時：
  - 交付改走建議討論：以該建議的討論 session 跑一個靜默回合，提示沿用 `followup.ResultPrompt`（不可信區塊），並附「這是你在此建議討論中交辦的 followup 結果；需要更新建議時用 inbox_advice_propose」；回合使用該輪新發的討論 token。
  - 結果另記入該建議的討論串：`Role="brain"`、`Via="console"`（inbox_advice_messages 的 CHECK 只允許 role user/brain、via telegram/console，見 migration 1795352965；不改表）、Text 為 `followup F-4 完成：<result_summary>`，控制台討論串看得到。
  - 交付成功後依 followup-delete-on-finish 規則刪除 followup；失敗保留，等下一次該建議討論回合開始時或下一次交付嘗試再送。
- advice_id 為 NULL，或建議已刪除（ON DELETE SET NULL 後為 NULL）：維持現行，交給主對話。
- 討論回合的訊息前綴 thread 是 `advice-N`（非整數）：討論 run 的 followup_add 收到這種 thread 時當作省略，照現行規則補聊天唯一的 topic。
- 建議討論 session 正在跑回合時：結果排隊，回合結束後交付（同主對話的 busy 行為）。

### 格式

- `followupPrompt` 加一行：「send_message 一律 format=richMessage，text 用 Telegram Rich Markdown（分段、條列）；result_summary 也用分段與條列，不要擠成一段。」
- `reportFollowup` 用於送出結果摘要時改用 richMessage；送出被拒時以純文字重送（沿用 :221-224 的退回寫法）。放棄、逾時、失敗等系統通知維持純文字。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - migration 測試（暫存 DB）：新欄位存在、既有列為 NULL、刪除建議後 followup 的 advice_id 變 NULL。
  - services/mcp：討論 run 建立的 followup 帶 advice_id；主對話建立的為 NULL；followup_list 顯示「來自 A-17」。
  - services/brain：帶 advice_id 的結果進建議討論 session、不進主對話；並記入討論串；建議不存在時進主對話；討論 session 忙碌時排隊後交付；交付失敗保留。
  - services/scheduler：briefing 含 richMessage 要求；結果摘要以 richMessage 送出、被拒時純文字重送；放棄通知仍純文字。
  - 契約測試（`GOWORK=off`）。