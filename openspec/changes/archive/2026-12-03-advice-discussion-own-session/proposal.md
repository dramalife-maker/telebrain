## Why

擁有者在收件匣某一則主動建議的討論窗送出訊息後，切到其他建議也看到「大腦思考中」。原因是每則建議的討論都在主對話裡以「回覆建議訊息」進行，大腦用主對話同一個 session 回答：所有建議與主對話共用一個忙碌狀態，一次只能回答一則，前幾輪讀過的內容也混在主對話裡。擁有者預期每則建議是獨立的對話。

## What Changes

- 每則主動建議的討論改用該則專屬的大腦 session：控制台送出的訊息、以及在 Telegram 主對話直接回覆該則建議（或其討論訊息）的訊息，都進同一個專屬 session，不再進主對話的 session。
- 專屬 session 的 agent session id 與 agent 名稱存在新資料表 `inbox_advice_sessions`（每則建議最多一列），下一輪以 resume 接續；已解決的建議不再 resume。
- 不同建議之間、建議與主對話之間可以同時回答，不設同時數量上限；同一則建議的訊息依序回答。
- 專屬 session 開新時不帶主對話的 memories、briefing、摘要與主對話的 system prompt；建議內容與來源快照照舊每輪附上；不再附「可讀專案、不可修改」的說明。
- 討論 API 的 `busy` 改為「這則建議的專屬 session 正在回答」，主對話忙碌不再影響。
- 專屬 session 的權限比照主對話（擁有者 2026-12-03 決定）：可讀寫檔、執行指令、使用 telebrain 全部 MCP 與 agent 自己裝的外部 MCP；移除討論回合的唯讀閘門、每個工具都徵詢、gated agent 要求與機密檔阻擋。建議分析與重新評估的隔離回合不變。
- 取代暫存中未實作的 `advice-thread-busy-per-advice`（它只改顯示、保留共用 session）。

## Non-Goals

- 不改建議分析、重新評估等隔離回合的權限。
- 不設同時回答的上限（擁有者決定）。
- 不讓專屬 session 綁定專案；工作目錄固定為大腦工作目錄。
- 不改 Telegram 上建議與討論訊息的呈現方式：大腦的回答仍以回覆的方式出現在主對話。
- 不搬移既有建議在主對話 session 裡的舊討論脈絡；改版後第一輪開新的專屬 session，靠每輪附上的討論紀錄接續。

## Capabilities

### New Capabilities

- `advice-discussion-session`: 每則主動建議的專屬大腦 session：路由、開啟與 resume、同時回答、不帶主對話記憶、忙碌狀態與 session 紀錄的保存。

### Modified Capabilities

- `inbox-advice-thread`: 控制台送出的討論訊息交給該則建議的專屬 session；討論 API 的 `busy` 改為該則專屬 session 是否正在回答；移除「討論回合唯讀讀取專案」。
- `inbox-console`: 思考提示只屬於送出的那則建議。
- `go-inbox-advice`: 移除討論回合的唯讀閘門與機密檔阻擋；gated backend 與 codex 規則不再適用於討論回合。
- `go-inbox-advice-thread`: 討論對齊 Rust 的範圍排除送出、API 與權限，契約測試移除 `Test_Inbox_Advice_DiscussionReadGate`。
- `thread-scoped-sessions`: 回覆主動建議的訊息不進該 chat/thread 的 session，改進該則建議的專屬 session。

## Impact

- 影響程式：services/brain/brain.go、services/brain/advice.go（slot 鍵、討論回合、Busy、閘門的回合登記）、services/conversation/discussion.go（Busy 與 Enqueue 的介面）、application/inbox/command/advice_thread.go（GetAdviceThread 的 busy）、domain/relay 或 MCP 回覆通道的鍵、views/js/inbox/thread.js（必要時）；討論回合的唯讀閘門（adviceReadGate、services/brain/secret.go 的機密檔阻擋、inbox.AdviceReadNote）在討論回合不再使用，沒有其他呼叫者的部分刪除。
- 契約測試：移除 contract-tests 的 `Test_Inbox_Advice_DiscussionReadGate`。
- 安全：別人寫的原文會進入有完整權限的 session，prompt injection 可能讓大腦改檔、執行指令或用 MCP 對外送出；擁有者已知悉並接受。
- 資料庫：新增資料表 `inbox_advice_sessions`（migration 位於 cmd/rdbms/migrate/files/，同步 schema.sql）；不改既有資料表。dev:dba 已審查，DDL 與 upsert 寫在 design.md。
- API：`GET /api/inbox/advice/{id}/thread` 欄位不變，`busy` 語意改變。
