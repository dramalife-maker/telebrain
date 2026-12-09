## 1. 資料

- [x] 1.1 依 design「Decisions」與 dev:dba 審查結果：關聯表 migration、回填、`todo_ref` 處理、repository 的連結／解除／重算。驗證：migration 與 repository 測試涵蓋「Two todos for one Advice」「Resolved only when all todos are closed」「Reopening a todo reopens the Advice」「Moving a todo to another Advice」「Unlinking」、略過的卡不被改。

## 2. 工具與讀取端

- [x] 2.1 [after: 1.1] `mytodo_add` 不擋已有待辦的卡；`mytodo_update` 新增 `advice_id`（含工具說明）；所有讀 `todo_ref` 的地方改用關聯（清單分類、按鈕、自動代問、結案判斷、heartbeat 來源）。驗證：MCP 測試與既有相關測試全綠。

## 3. 畫面

- [x] 3.1 [after: 2.1] 控制台與 Mini App 卡片列出全部待辦編號；Telegram 按鈕多筆時「已加入待辦 #12 等 2 筆」。驗證：`scripts/test-views.cjs`、`scripts/test-mini.cjs`。

## 4. 整體驗證

- [x] 4.1 [after: 3.1] 契約測試（`GOWORK=off`）全綠；`CHANGELOG.md` Changed 一句白話（一張建議可以拆成多筆待辦，全部做完才結案；AI 也能把待辦改連到別張建議）；`make build`、`make test`、`make linter` 通過。

## 5. 擁有者驗收

- [ ] 5.1 [after: 4.1] 擁有者把一張建議拆成兩筆待辦，完成一筆時卡片仍在，兩筆都完成才結案。