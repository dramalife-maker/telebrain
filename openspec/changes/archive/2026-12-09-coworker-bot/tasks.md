## 1. 設定與資料

- [x] 1.1 依 design「設定」「資料（dev:dba 已審）」「轉問」：`features.coworker_bot`、`ChatAccess.Kind`／`MemoryTags`、驗證、`chat_allowed` 欄位與 `coworker_questions` 表的 migration（dev:dba 審過的 DDL）、repository。驗證：設定與 migration 測試涵蓋「Habit tag cannot be allowed」、主場群組不得為 coworker、跑兩次無變化。

## 2. 路由與 session

- [x] 2.1 [after: 1.1] 落實「Coworker groups are configured and gated」與「Coworker sessions are confined」的路由與 session 部分（design「路由與 session」「安全審查補充」）。驗證：涵蓋「Kind change forgets the session」、「Feature off ignores the group」「Rate limit」「No owner context in a coworker session」、非 claude-code 固定句、發問者前綴。

## 3. 工具與轉問

- [x] 3.1 [after: 2.1] coworker MCP 工具組與記憶篩選、獨立開啟模式（design「工具」「安全審查補充」）。驗證：涵蓋「Only allowed memories are visible」；開啟參數沒有 resident token、沒有 HomeGate，工具清單恰為七個；忽略 agent 傳入的 chat_id；附件回固定句。
- [x] 3.2 [after: 3.1] 落實「Unanswerable questions go to the owner」（design「轉問」）。驗證：涵蓋「Owner answer is posted back」「Someone else cannot answer」、群組改回 trusted 後不貼、重複回覆、dismiss、記下來只存答案、10 筆上限與每回合 1 次。

- [x] 3.3 [after: 2.1] 落實「Owner-side automation cannot target coworker groups」（擁有者 2026-12-08 決定先擋）：排程、followup、心跳、非 coworker session 的 send_message／send_file 拒絕以同事群組為目標；既有目標在執行時略過並記錄。驗證：涵蓋「Schedule to a coworker group is refused」「Existing schedule is skipped after the kind change」與 send_message 拒絕。

- [x] 3.4 [after: 3.3] 控制台排程（含 followup／心跳若有聊天下拉）的聊天選單不列同事群組。驗證：test-views 涵蓋同事群組不出現在下拉。

## 4. 畫面

- [x] 4.1 [after: 1.1] 設定頁類型切換、可讀標籤、摘要列、實驗開關（照 `dist/proto/coworker-bot.html` ①②，圖示優先）。驗證：`scripts/test-views.cjs`。

## 5. 文件與整體驗證

- [x] 5.1 [after: 3.2, 3.3, 4.1] `AGENTS.md` 記錄同事群組；`.claude/docs/problems/untrusted-turn-gate-gaps.md` 補一節（同事群組的邊界與已知限制）；`CHANGELOG.md` Added 一句白話；契約測試含同事群組端對端情境（假 bot、假 agent）；`make build`、`make test`、`make linter`、`make wire`、test-views 全綠。

## 6. 擁有者驗收

- [x] 6.1 [after: 5.1] 擁有者把一個測試群組設成同事群組，同事 @Bot 問到記憶裡的事與記憶外的事，確認回答、轉問、貼回與記下來。（擁有者已驗收 2026-12-09）