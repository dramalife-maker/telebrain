## 1. 實作

- [x] 1.1 落實 design「候選標題欄位」的 migration 與 model：migration 1797500000（`DependsOn` 指向 commit 時最後一個 migration）、`schema.sql`、`Title` 欄位與 repository 讀寫、`Normalized()` 清理。驗證：migration 測試（既有列 NULL、重跑無錯、41 字與空白被拒）；`SaveDigest` 帶 100 字多行標題不失敗。
- [x] 1.2 [after: 1.1] 落實 design「分類器回傳標題」與需求「Classifier gives a title for tasks」。驗證：情境「Task gets a title」「Bad title does not fail the digest」「Missing title is tolerated」；既有分類器測試（訊息當資料、重試一次）仍通過。
- [x] 1.3 [after: 1.2] 落實 design「清單顯示」「待辦標題」與需求「Confirm list shows the title」「Todos from candidates use the title or a clean fallback」。驗證：情境「Entry shows title」「Candidate with title」「Candidate without title」「No chat title either」，含建議無 AI 標題的退路；不得真的發 Telegram 訊息。
- [x] 1.4 [after: 1.3] `CHANGELOG.md` Changed 一句白話；`make build`、`make test`、`make linter`、契約測試（`GOWORK=off`）全綠。

## 2. 擁有者驗收

- [ ] 2.1 [after: 1.4] 擁有者在下一次摘要清單看到標題，按「加入待辦」後待辦標題是那個標題。驗證：擁有者確認。
