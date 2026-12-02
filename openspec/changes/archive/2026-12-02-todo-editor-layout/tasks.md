## 1. 實作

- [x] 1.1 [after: date-input-zh-placeholder] 落實 MODIFIED Requirement「Todo editor dialog」：依 `source/todo-editor.html`（擁有者確認；不含「只填日期」勾選）重排 `views/index.html` 的編輯彈窗與 CSS（沿用 `tokens.css` 的 todo 狀態色）；`todos.js` 填值（開始 `datetime-local`，只有日期時以 00:00 顯示；期限只取日期）、狀態分段按鈕、狀態行與時長（每分鐘更新，關閉時停止計時）、存檔差異規則（狀態有變才送、開始欄位被改才送 `start_at`、期限日期被改才送只含日期的 `due_at`）。存檔後依既有 reload 機制刷新。原本「時間沒有日期」的錯誤情境隨欄位合併移除。驗證：test-views 涵蓋規格全部情境（含時長文字、只改標題不送 `due_at`／`start_at`、改狀態只送 `status`、重開後顯示後端補的開始）；調整既有編輯器情境的欄位選擇器，不放寬斷言。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `scripts/test-views.cjs` 通過；`make build` 通過；在系統匣視窗實際開一次進行中與已完成的待辦。
