## 1. 實作

- [x] 1.1 落實 design「同步紀錄欄位」：migration 1797400000（可重跑、跨欄位 CHECK，不支援則拿掉）。驗證：migration 測試（重跑無錯、半設被拒、刪待辦／刪建議連帶刪除），暫存資料庫。
- [x] 1.2 [after: 1.1] 落實 design「待辦內文的產生」與「建立時記錄」及需求「Whole-advice todos record their auto-written content」：domain 純函式；`AcceptAdvice` 與重新評估 `addTodo` 改用它並同交易寫紀錄。驗證：情境「Re-evaluation todo gets full content」「Subtask has no record」；domain 表格測試（空段省略、答案格式、原文含 `---` 仍正確、時區）。
- [x] 1.3 [after: 1.2] 落實 design「建議變動時同步」與需求「Advice changes update the todo content」：三個寫入點同交易同步、內容未變不寫、期限只補空、走 todo 寫入路徑。驗證：情境「Answered question appears in the todo」「No change means no write」「Closed todo is not touched」「Existing due date is kept」；在讀與寫之間注入擁有者編輯，確認不被覆蓋。
- [x] 1.4 [after: 1.3] 落實 design「停止與恢復」與需求「Owner edits stop the sync until resumed」：API `advice_sync`、resume 端點、待辦編輯畫面提示與按鈕（圖示優先、按前確認）。驗證：情境「Edited todo is kept」「Resume restores sync」「Old todo can be brought in」；controller 測試含 done 時 409；前端測試；UI 由工人 content review，擁有者外觀驗收見 2.1。
- [x] 1.5 [after: 1.4] `CHANGELOG.md` Added／Changed 各一句白話；`make build`、`make test`、`make linter`、契約測試（`GOWORK=off`）全綠。

## 2. 擁有者驗收

- [ ] 2.1 [after: 1.5] 擁有者在一張由建議轉成的待辦上看到建議更新後內文跟著變、問題答案出現；手動改內文後看到停止提示，按恢復後恢復。驗證：擁有者確認。
