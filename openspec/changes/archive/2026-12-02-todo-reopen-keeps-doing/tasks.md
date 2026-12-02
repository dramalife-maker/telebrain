## 1. 確認後端

- [x] 1.1 確認 `PATCH /api/todos/{id}` 從 `done` 改 `doing` 時會保留開始時間。如果會清掉，就修 `application/todo/command`，只改這個轉換。驗證：單元測試涵蓋「done→doing 保留開始時間」；預期轉綠：若原本會清，這個測試會從紅轉綠。

## 2. 前端

- [x] 2.1 [after: 1.1] 落實 MODIFIED「Todo status controls」「Completed todos on Overview」：`views/js/planning/overview.js` 取消打勾時，依開始時間決定送 `doing` 或 `open`（只有日期時以當天 00:00 比較，用本機時間）。行事曆的狀態循環與復原提示不動。驗證：test-views 涵蓋兩個新情境與「Reopen from the group」；時間判斷用相對時間（一小時前、明天），不注入時鐘；既有總覽情境不放寬斷言。

## 3. 整體驗證

- [x] 3.1 [after: 2.1] `make build`、`make test`、`make linter` 通過；`scripts/test-views.cjs` 通過；有改後端時 `make contract-test` 全綠；`spectra validate todo-reopen-keeps-doing`。
