## 1. 資料

- [x] 1.1 followups 新增 advice_id 欄位的 migration（design「記住來源建議」，已過 dev:dba 審查）。驗證：暫存 DB migration 測試——欄位存在、既有列為 NULL、刪除建議後變 NULL。

## 2. 行為

- [x] 2.1 [after: 1.1] 討論 run 帶建議 id，followup_add 存 advice_id，followup_list 顯示來源（design「記住來源建議」）。驗證：services/mcp 測試，討論建立帶 advice_id、主對話建立為 NULL。
- [x] 2.2 [after: 2.1] 落實「Followups created in an advice discussion report back to that discussion」（design「結果交回建議討論」）。驗證：情境「Result returns to the advice discussion」「Advice deleted before completion」「Main conversation followup unchanged」，加忙碌排隊與交付失敗保留。
- [x] 2.3 落實「Followup output is formatted as rich messages」（design「格式」）。驗證：情境「Result summary sent as rich message」「Refused rich message falls back」，briefing 含 richMessage 要求、放棄通知仍純文字。

## 3. 整體驗證

- [x] 3.1 [after: 2.2, 2.3] 契約測試（`GOWORK=off`）全綠；`make build`、`make test`、`make linter` 通過；`CHANGELOG.md` Changed 一句白話（在建議討論裡交辦的 followup，結果會回到那張建議；followup 回覆改成分段排版）。

## 4. 擁有者驗收

- [x] 4.1 [after: 3.1] 擁有者在建議討論裡交辦一件事，完成結果出現在那張建議的討論；followup 回覆分段易讀。 2026-12-10 擁有者指示封存。