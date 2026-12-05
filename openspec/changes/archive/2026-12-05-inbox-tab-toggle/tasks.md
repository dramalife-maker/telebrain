## 1. 設定與畫面

- [x] 1.1 落實 `settings-web-ui`「Inbox tab visibility」的設定：`domain/settings/registry.go` 註冊 `inbox.show_tab`（布林、預設 true），Config 結構加欄位，比照 `features.todo_sync`。驗證：設定 round-trip 單元測試與契約測試（`GOWORK=off`）涵蓋預設 true、存 false 後重讀仍為 false。
- [x] 1.2 [after: 1.1] 設定 → 收件匣最上方加開關「在頂端顯示收件匣頁籤」；儲存後立即套用到頂端頁籤（比照 `applyTodoSyncFeature` 的即時套用），該路徑不計入需重啟的變更、不標成待套用；關閉時隱藏頁籤與未處理數字，網址直接開收件匣仍可用。驗證：`scripts/test-views.cjs` 涵蓋「Hide the tab」「Default shows the tab」「Inbox still reachable by URL」。
- [x] 1.3 [after: 1.2] `CHANGELOG.md` Unreleased 一句白話；順手修正 `AGENTS.md` 中建議討論 session 的工作目錄說明（實際為 agent 的家，不是 brain 工作目錄）；`make build`、`make test`、`make linter` 通過，`scripts/test-views.cjs` 與契約測試全綠。

## 2. 擁有者驗收

- [x] 2.1 [after: 1.3] 擁有者在設定 → 收件匣關掉開關並儲存，頂端收件匣頁籤立即消失；再打開後重新出現。（擁有者已驗收 2026-12-05）

