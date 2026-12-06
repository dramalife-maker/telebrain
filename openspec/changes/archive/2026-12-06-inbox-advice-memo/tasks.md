## 0. 前置

- [x] 0.1 確認 `memory-index-on-demand` 已完成（記憶新欄位、`DisplayTitle`、`Similar`、驗證規則、`/api/memories/tags` 可用）；未完成不開工。

## 1. 分析結果

- [x] 1.1 [after: 0.1] 落實「Structured suggestions from isolated analysis」與 design「分析結果的 kind 與 memo」：`AdviceAnalysisResult` 加 `Kind`、`Memo`，解碼（kind 缺少視為 action）、`Validate`（fyi 規則、skip／duplicate 不得帶 memo、memo 用記憶驗證、總字數含 memo）、提示加入知會規則與 schema、存入前補標籤。驗證：domain 單元測試涵蓋「Shared information becomes an informational suggestion」「Informational suggestion without memo fails」「Result without kind is an action」「Malformed output is not sent」（memo 超限）；分析提示快照測試更新。
- [x] 1.2 [after: 1.1] 落實「Telegram notification labels informational Advice」：通知文字加「【知會】」，重新評估保留 kind 與 memo。驗證：格式化單元測試涵蓋「Informational Advice is labelled in Telegram」；重新評估測試斷言 kind、memo 不變。

## 2. 後端 API

- [x] 2.1 [after: 1.1] 落實「Save an Advice memo to long-term memory」（design「記下來 API」「已記下的顯示」）：同一交易寫記憶（全域、`source_advice_id`）與 fyi 略過；`GET /api/inbox` 加 `kind`、`memo`、`memories`。驗證：命令與 controller 測試涵蓋「Informational memo is saved and the Advice leaves the list」「Action memo keeps the Advice open」「Memo replaces an existing memory」「Invalid memo writes nothing」「Handled Advice rejects a memo」、全域筆數滿；契約測試（`GOWORK=off`）涵蓋 fyi 記下後 `GET /api/inbox` 不再列出。
- [x] 2.3 [after: 1.1] 落實「Advice kind can be changed」（design「改變卡片類型」）：kind API；`AcceptAdvice` 與 `mytodo_add` 連結時同交易改成 action（先 grep 所有寫 `todo_ref` 的路徑）。驗證：命令與 controller 測試涵蓋「Adding an informational Advice to todos makes it an action」「Owner switches the kind manually」「Unknown kind is rejected」、未開啟回 400；Telegram 加入待辦也轉 action。
- [x] 2.2 [after: 1.1] 落實「Related memories and Advice」（design「相關」）。驗證：查詢單元測試涵蓋「Related lists the same-tag memory and the same-chat Advice」「Unrelated items are not listed」、上限與排序。

## 3. 建議討論

- [x] 3.1 [after: 1.1] 落實「Brain proposes memo changes」（design「提議修改 memo」）：`AdviceProposal.Memo`、指紋、`inbox_advice_propose` 的 `memo` 參數與描述。同時落實「Brain proposes a kind change」（`AdviceProposal.Kind`、`kind` 參數）。驗證：domain 與 MCP 單元測試涵蓋「Discussion proposes a new expiry」「Discussion proposes turning an informational Advice into an action」、memo 驗證失敗回錯誤。
- [x] 3.2 落實「Discussion sessions cannot write memories」（design「討論 session 不能寫記憶」）。驗證：MCP 測試涵蓋「Discussion session does not see memory writes」、直接呼叫被拒；主聊天仍看得到三個寫入工具。

## 4. 控制台

- [x] 4.1 [after: 2.1, 2.2, 2.3, 3.1] 落實「Informational Advice label」「Advice memo draft and save」「Related section in Advice detail」（design「控制台建議詳情」），版面照 `dist/proto/memo.html` A＋R1；提議框加「記憶草稿」欄位。提議框另加「卡片類型」欄位。驗證：`scripts/test-views.cjs` 涵蓋「Informational Advice shows its label」「Owner turns an informational Advice into an action」「Adding to todos switches the action row」「Informational memo is saved in one press」「Owner edits the draft and replaces an old memory」「Action Advice without memo opens a prefilled form」「Saved action Advice shows the memory」「Related section expands a memory」「No related items hides the section」；既有收件匣情境通過。

## 5. 文件與整體驗證

- [x] 5.1 [after: 1.2, 3.2, 4.1] `AGENTS.md` 收件匣段落記錄知會、記下來、相關與討論 session 工具範圍；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`scripts/test-views.cjs` 與契約測試全綠。

## 6. 擁有者驗收

- [x] 6.1 [after: 5.1] 擁有者遇到一則同事同步的知會卡，確認草稿、按「記下來」後卡片收尾；在**新開的主聊天 session** 問到該資訊時助手查得到；在建議討論裡請助手改有效期並採用。（擁有者已驗收 2026-12-06）
