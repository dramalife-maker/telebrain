## 1. 實作

- [x] 1.1 落實「Memory editing uses a side drawer」（design「Decisions」，含圖示優先）。驗證：`scripts/test-views.cjs` 涵蓋「Edit a memory in the drawer」「Add a memory with the same drawer」「Unsaved changes ask before closing」、刪除確認、字數超過停用儲存；既有記憶頁測試改走抽屜。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Changed 一句白話（記憶的編輯與新增改在右側抽屜）；`make build`、`make test`、`make linter`、test-views 通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在記憶頁用抽屜編輯一筆長內容的記憶並儲存，清單停在原處。（擁有者已驗收 2026-12-08）