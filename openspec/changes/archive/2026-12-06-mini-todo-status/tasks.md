## 1. 手機前端

- [x] 1.1 落實 `mini-app-ui`「Mini App todos tab」的修改（design「清單」「編輯面板狀態按鈕」），版面照 `dist/proto/mini-todo-status.html`。驗證：`scripts/test-mini.cjs` 涵蓋「Todo in progress is marked and listed first」「Status changed from the sheet is saved at once」「Failed status change reverts the control」「New todo has no status control」，既有「Completing a todo」「Failed completion is reverted」照舊通過；深色主題下進行中顏色可辨識。

- [x] 1.2 擁有者 2026-12-06 追加（選 A）：已完成區改為最近 7 天、依完成日期分組（今天／昨天／M/D（週）），最底「顯示更早」每次多載前 7 天並接在下面（`MINI_COMPLETED_DAYS` 改 7）。驗證：`scripts/test-mini.cjs` 涵蓋「Completed todos are grouped by day for the last week」「Show earlier appends the previous week」。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `CHANGELOG.md` Added 一句白話（例：手機 Mini App 的待辦可以看到和切換「進行中」）；`make build`、`make test`、`make linter` 通過，`scripts/test-mini.cjs` 與 `scripts/test-views.cjs` 全綠。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在手機 Mini App 打開一個待辦，切成「進行中」，清單上出現標籤並排到最前面；再切回「未開始」。（擁有者已驗收 2026-12-06）
