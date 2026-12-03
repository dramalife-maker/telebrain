## 1. 資料表

- [x] 1.1 落實 Requirement「Advice sessions resume across turns and restarts」的保存部分：新增 migration 建立 `inbox_advice_sessions`（DDL 依 design.md「session 紀錄存在新表 inbox_advice_sessions」），同步 `cmd/rdbms/migrate/files/schema.sql`；repository 提供「依建議 id 讀取（排除已解決）」與「upsert」。驗證：migration 測試涵蓋建立後外鍵為 CASCADE、重跑無變化、空白 agent／acp_session_id 違反 CHECK、未知 advice_id 違反外鍵、upsert 兩次只留一列且為新值、刪除批次連帶刪除；repository 測試涵蓋已解決建議讀不到紀錄；`services/events/tables_test.go` 斷言 `TopicsOfTables([]string{"inbox_advice_sessions"})` 為空。全部使用暫存資料庫。

## 2. 大腦專屬 session

- [x] 2.1 [after: 1.1] 落實 Requirement「Each advice discussion has its own brain session」「Advice sessions resume across turns and restarts」「Advice sessions start without home context」「Advice sessions have the permissions of the home conversation」，以及 MODIFIED 的「Send a discussion message from the panel」「Each chat/thread maps to exactly one session」「Untrusted turns need a backend that asks before every tool」「Codex runs isolated inbox analysis turns without shell or write access」（依 design.md「agent 的選擇」「開新時的引導」「權限比照主對話」）：回覆建議的訊息（控制台送出與 Telegram 回覆）改由以建議 id 區分的專屬 slot 回答；開啟時有紀錄就以紀錄的 agent resume，紀錄的 agent 停用或 resume 失敗就用設定的大腦 agent 開新並覆寫紀錄；開新時不送 briefing、memories、摘要與主對話紀錄的 system prompt，工作目錄為大腦工作目錄；權限、MCP、啟動參數與未綁專案的主對話 session 相同（不切 askEveryTool、不掛 adviceReadGate、不檢查 gated backend）；每輪附 `inbox.DiscussionNote`，不再附 `inbox.AdviceReadNote`；回合結束保存紀錄並關閉 agent 行程；回答照舊回覆到主對話並記為該則建議的 brain 訊息。同時刪除討論回合不再使用且無其他呼叫者的程式（`runDiscussion` 的換 session 流程、`beginAdviceTurn`／`turns`、`adviceReadGate`、`reachesSecret`、`AdviceReadNote` 與其測試）。驗證：`services/brain` 單元測試以假 backend 涵蓋——回覆建議的訊息不在主對話 slot 開回合；第二輪以紀錄的 session id resume；紀錄的 agent 停用時改開新並覆寫；新 session 沒收到 briefing／memory／summary 提示；開啟參數（askEveryTool、gate 種類）與未綁專案的主對話 session 相同；cursor agent 可討論、不回 gated-agent 錯誤；codex 討論回合使用主對話 session 的啟動參數；建議分析回合在 cursor 上仍回 gated-agent 錯誤；回合結束後專屬 session 已 Close。
- [x] 2.2 [after: 2.1] 落實 Requirement「Advice sessions answer concurrently」：不同建議、建議與主對話同時回答，同一則建議依序；專屬回合的 `send_message` 回覆以專屬回覆鍵存取，與主對話及其他建議分開（依 design.md「回覆通道與主對話分開」，先確認 `FlexibleID` 與 MCP 工具是否接受專屬鍵，不接受就改在 relay 鍵加建議 id）。驗證：決定性單元測試以注入延遲讓 #12 的回合卡住——#15 的回合在 #12 結束前完成；主對話一般訊息在 #12 結束前完成；#12 的第二則訊息在第一輪結束後才開始；#12 與主對話同時 `send_message` 時各自拿到自己的回覆。

## 3. 忙碌狀態與前端

- [x] 3.1 [after: 2.1] 落實 Requirement「Advice thread API」的 busy：`Brain` 提供依建議 id 判斷專屬 session 是否正在回答，`services/conversation/discussion.go` 的 port 與 `application/inbox/command/advice_thread.go` 的 `GetAdviceThread` 改用它。驗證：單元測試涵蓋「#12 回答中 → #12 busy true、#15 false」「主對話回答中 → #12 false」。
- [x] 3.2 落實 Requirement「Send a message from the discussion panel」的「Note stays with its advice」：確認 `views/js/inbox/thread.js` 的本地思考狀態（`localThinkingAdviceId`、`#inbox-thread-thinking`）切換建議時不帶到其他建議，有就修。驗證：`scripts/test-views.cjs` 新增情境「#12 送出後切到 #15，#15 不顯示思考提示；切回 #12 仍顯示」並通過。

## 4. 契約測試與文件

- [x] 4.1 [after: 2.1] 落實 Requirement「Advice discussion parity」：刪除 `contract-tests/inbox_advice_thread_test.go` 的 `Test_Inbox_Advice_DiscussionReadGate` 與只供它使用的 helper；`AGENTS.md` 中描述討論回合唯讀閘門、每個工具都徵詢、gated agent 拒絕討論的段落改為現況；`CHANGELOG.md` 的 Unreleased 記一筆 Changed（每則建議獨立 session、權限比照主對話）。驗證：`GOWORK=off` 跑契約測試第一到十一批全綠；人工檢視 AGENTS.md 不再宣稱討論回合唯讀。

## 5. 整體驗證

- [x] 5.1 [after: 1.1, 2.2, 3.1, 3.2, 4.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過。

## 6. 擁有者驗收

- [x] 6.1 [after: 5.1] 重啟後，擁有者在建議 A 送出訊息，立刻切到建議 B 送出：B 不顯示 A 的思考提示且不必等 A 回完；A 回覆後再問一句接續前文的問題，大腦記得上一輪；在 Telegram 回覆 A 的大腦訊息，回答接續同一段討論。（擁有者 2026-12-03 決定未實測先封存，尚未遇到並行討論情境）
