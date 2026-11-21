## Why

DBA 審查 Go 版 SQLite 設計後列出幾項正確性問題，必須在使用者第一次用複製的真實資料庫跑 Go 版之前修好：

- `projects.created_at` 沿用 Rust 寫入的 UTC 無時區文字，但 `models.Time` 要求帶時區，任何一筆舊專案都會讓 `/api/projects` 與 `/project` 讀取失敗。
- migration 執行器先寫入 dirty 紀錄才執行 `Up`，兩者不在同一個交易；任何一支失敗，之後每次啟動都會卡在「fix it manually」。
- 連線使用 deferred 交易，也沒有限制連線數。先讀後寫的交易遇到並發 commit 時，會立即回 `SQLITE_BUSY`，不等 `busy_timeout`。
- `1795181517` 重建 sessions 時沒處理指向已刪除專案的 `project_id`，外鍵會讓整支 migration 失敗。
- `SettingsRepository.Load` 四次讀取沒有共用 snapshot，可能讀到新舊混合的設定。

## What Changes

- 新增 migration，把 `projects.created_at` 轉成與其他時間欄位相同的 `+08:00` 格式。
- migration 執行器：`Up` 與版本紀錄寫入放進同一個交易，失敗時不留紀錄，下次啟動重試；移除 `schema.sql` 中在交易內無效的 `PRAGMA`（連線 DSN 已設定）。
- 連線設定：DSN 加 `_txlock=immediate`、`synchronous(NORMAL)`，連線池 `SetMaxOpenConns(4)`。
- 修正 `1795181517`：`project_id` 指向不存在的專案時改為 NULL（尚未套用到真實資料，直接修改既有 migration）。
- `SettingsRepository.Load` 的讀取包進同一個交易。

## Non-Goals

- 排程相關資料表的重建與共用重建 helper（併入 `go-schedules`）。
- `todos` 外鍵與 `AUTOINCREMENT`、專案名稱不分大小寫唯一索引、JSON／布林 CHECK 等（之後的 `go-db-cleanup`，todo 同步搬到 Go 前完成）。

## Capabilities

### New Capabilities

- `go-db-hardening`：Go 版 SQLite 連線、migration 執行器與既有 migration 的正確性要求。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-db-hardening（新）
- Affected code（go-rewrite 分支）:
  - New: `cmd/rdbms/migrate/files/` 下轉換 `projects.created_at` 的 migration 與測試
  - Modified: `pkg/rdbms/open.go`、`cmd/rdbms/migrate/migrate.go`、`cmd/rdbms/migrate/files/schema.sql`、`cmd/rdbms/migrate/files/1795181517_update_sessions_table.go`、`database/repository/settings.go`
  - Removed: none
