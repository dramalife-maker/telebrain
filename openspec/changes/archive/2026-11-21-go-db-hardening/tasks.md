## 1. migration

- [x] 1.1 落實 Requirement「Failed migrations can be retried」：`cmd/rdbms/migrate/migrate.go` 改為 `Up` 與版本紀錄寫入同一個 `Transaction`，失敗不留紀錄；既有 dirty 紀錄的處理維持報錯；移除 `files/schema.sql` 中在交易內無效的 `PRAGMA`（`journal_mode`、`synchronous`、`foreign_keys` 等）。驗證：以會失敗的假 migration 測試「失敗不留紀錄、修好後重跑成功」；既有 migrate 測試全綠。
- [x] 1.2 [after: 1.1] 落實 Requirement「Session rebuild tolerates orphan projects」：修改 `1795181517`，`project_id` 不在 `projects` 時寫入 NULL。驗證：在 `session_schema_test.go` 加孤兒 `project_id` 案例，先紅後綠。
- [x] 1.3 [after: 1.1] 落實 Requirement「Migrated time columns are readable」：新增 migration，以 `1795181515` 相同公式把 `projects.created_at` 轉為 `+08:00`，可重跑。驗證：migration 測試涵蓋 UTC 無時區轉換、已轉過不變、重跑不變；以 Rust 格式的專案列執行 migration 後 `ProjectRepository.List` 成功。

## 2. 連線與讀取

- [x] 2.1 落實 Requirement「Concurrent writers wait instead of failing」：`pkg/rdbms/open.go` 的 DSN 加 `_txlock=immediate` 與 `synchronous(NORMAL)`，設定 `SetMaxOpenConns(4)`；確認交易內沒有誤用外層 `db`。驗證：`open_test.go` 斷言 PRAGMA 值；並發「先讀後寫」測試（例如 10 個 goroutine 對同一列做 `TodoTypeRepository.Update`）不出現 `database is locked`。
- [x] 2.2 落實 Requirement「Settings load is a consistent snapshot」：`SettingsRepository.Load` 的四次讀取包進同一個交易。驗證：並發 Save／Load 測試不出現新舊混合。

## 3. 整體驗證

- [x] 3.1 [after: 1.2, 1.3, 2.1, 2.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試已搬移部分以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；在根目錄 `telebrain.db` 的暫存副本上執行 `go run . rdbms migrate`，確認 sessions、agents、projects 資料保留、`PRAGMA foreign_key_check` 無輸出、`/api/projects` 可讀。
