## 1. 重建 migration

- [x] 1.1 落實 Requirement「Todo tables enforce referential integrity」、「Todo ids are never reused」與「Todo time and value formats are constrained」：以 `go-schedules` 的改名舊表重建 helper，在同一支 migration 內依序重建 `todo_connectors`、`todo_types`、`todo_sync_settings`、`todos`、`todo_sync_links`、`todo_sync_runs`；schema、孤兒清理、時間轉換、sequence 高水位與預檢依 proposal 與 DBA 第二次審查的 SQL 草案（實作前在 Rust 舊資料副本上驗證）；同支 migration 調整 `memories` 預設時間、建立 `projects` 的 `lower(name)` 唯一索引（有重複時預檢中止並列出）。驗證：建立「Rust 舊資料」fixture（孤兒 type_id、孤兒連結、UTC `last_push_at`、被刪 connector 留下的高水位、無 external_id 的 active 連結、名稱只差大小寫的專案），測試 migration 後資料保留、孤兒依規則處理、時間轉換、新 connector id 大於高水位、`foreign_key_check` 無輸出、重跑不變；不合格式的列會被預檢列出並中止。

## 2. 執行器與 Go 端

- [x] 2.1 落實 Requirement「Database is backed up before migrations」：執行器有未套用版本時，先在交易外 `VACUUM INTO '<db>.bak-<version>'`，失敗就不套用。驗證：測試有待套用版本時產生備份、無待套用時不產生、備份失敗時不套用。
- [x] 2.2 [after: 1.1] Go 端配合：`todo.go`、`session.go` 的 `ORDER BY datetime(col)` 改為直接依欄位排序，已完成待辦列表加上限；FK 錯誤（SQLite 擴充碼 787）轉成 `ErrTypeNotFound`／`ErrUnknownConnector`；刪除類型時保留明確的 `UPDATE todos SET type_id=NULL, updated_at=?`；更新受外鍵影響的既有測試資料（例如 `todo_test.go` 未建 connector 的 `default_connector_id`）；新增測試：從連線池取多條連線，每條 `PRAGMA foreign_keys` 都是 1。驗證：上述單元測試；`make test` 全綠。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試已搬移部分以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；在 telebrain-go `telebrain.db` 的暫存副本上執行 `go run . rdbms migrate`（使用者已授權，副本用完即刪），確認待辦、類型、connector、連結筆數依清理規則保留、`foreign_key_check` 無輸出、`integrity_check` 為 ok、產生了備份檔。
