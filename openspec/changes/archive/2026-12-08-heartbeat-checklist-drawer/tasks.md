## 1. 實作

- [x] 1.1 落實「Custom checklist is edited in a side drawer」（design「Decisions」）。驗證：`scripts/test-views.cjs` 涵蓋「Edit and save in the drawer」「Closing with unsaved changes asks first」、焦點回復、儲存失敗不關。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Changed 一句白話（心跳的自訂項目改在右側抽屜編輯）；`make build`、`make test`、`make linter` 與 test-views 通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在心跳頁用抽屜編輯並儲存自訂項目。（擁有者已驗收 2026-12-08）