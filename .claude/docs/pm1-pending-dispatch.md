# pm1 待派工項

工人忙碌或尚未決定開工的項目；派出後刪掉該項。

- [ ] 前端共用元件總表與規則（2026-12-23 擁有者同意，等 PR #28 合併後派五號）：`docs/design/frontend.md` 開頭加一段總表，列 `shared/`、`core/` 可直接用的函式與用途；`CLAUDE.md` 加一條「寫前端前先查這份清單，有現成的就用，新的共用邏輯放 `shared/`」。不另寫 skill。

已派五號（2026-12-23）：worker 問題通知立刻送。

已決定不修：擁有者在問題送達的同一秒內回答會被判成沒附答案（Telegram 時間只到秒）。放寬比較會讓問題之前說的話被當成回答。

- [ ] 刪除不再使用的 `inbox_screen_verdicts`（PR #26 起不用；2026-12-22 擁有者同意先留著，讓退回 v0.40.0 時舊程式還能讀）。等之後一版發布、確定不會退回 0.40.x 再開 migration 刪表，派 dev:dba 看一眼。

- [ ] 390 寬時待辦的復原提示蓋住「新增待辦」鈕（2026-12-23 pm2 驗收 PR #28 截圖發現，既有問題，低優先）：截圖 `%TEMP%\tb-ui-shots\pr28\todo-undo-390.png`。
- [ ] Mini App 沒有測到提議的 kind 比對（`adviceProposalChanges` 少比 kind 時 test-mini 仍綠），補一個 test-mini 情境。低優先。
