## Why

DBA 兩次審查列出待辦相關資料表在搬移待辦同步前必須處理的問題：
- `todos` 的 id 會被重用，沒有外鍵，新待辦可能繼承舊的同步連結，推到錯的外部任務。
- `todo_sync_links.last_push_at`、`todo_sync_runs.started_at`／`ended_at` 仍是 Rust 寫的 UTC 無時區文字，Go 一讀就報錯。
- 重建 AUTOINCREMENT 表會丟失 `sqlite_sequence` 高水位，新 connector 可能拿到已刪 connector 的舊 id。
- 缺少索引與格式約束，`todos`／`memories` 的預設時間仍是 UTC 無時區。

## What Changes

- 新 migration：在執行器交易內，以 `go-schedules` 的「改名舊表重建」helper，依序重建 `todo_connectors`、`todo_types`、`todo_sync_settings`、`todos`、`todo_sync_links`、`todo_sync_runs`。
  - 外鍵：`todo_types.connector_id`、`todo_sync_settings.default_connector_id` → `todo_connectors` `ON DELETE SET NULL`；`todos.type_id` → `todo_types` `ON DELETE SET NULL`；`todo_sync_links`、`todo_sync_runs` → `todos`／`todo_connectors` `ON DELETE CASCADE`。
  - `todos` 改 AUTOINCREMENT；保留 `todo_types`、`todo_connectors` 的 sequence 高水位。
  - 時間欄位 CHECK 鎖住 `+08:00` 格式，同步相關時間由 UTC 轉換；JSON 與布林欄位加 CHECK；`update_tool`／`update_args` 必須成對。
  - 孤兒清理：指向不存在 connector／type 的參照設 NULL；待辦或 connector 不存在的連結丟棄；`active=1` 但沒有 `external_id` 的連結降為 0；不刪待辦。
  - 開頭先預檢不合格式的列，列出 id 後中止。
  - 索引：`todos(type_id)`、已完成待辦的 `(completed_at DESC, id DESC)` 部分索引、`todo_sync_links(connector_id)`。
- `todos`、`memories` 的預設時間改為 `+08:00`；`projects` 加 `lower(name)` 唯一索引（建立前先檢查重複）。
- 執行器在有未套用版本時，先於交易外 `VACUUM INTO` 備份資料庫。
- Go 端：`ORDER BY datetime(col)` 改為直接依欄位排序（含 `session.go`），已完成待辦列表加上限；FK 錯誤轉成領域錯誤（type 不存在、connector 不存在）；測試加入「每條連線 `foreign_keys` 都是 1」。

## Non-Goals

- 待辦同步本身的搬移（`go-todo-sync`）。
- `memories.chat_id` 改 INTEGER、單句 upsert、`SkipDefaultTransaction`（之後再做）。
- 被其他表參照的父表重建模式（本份重建的表目前都沒有被外部參照）。

## Capabilities

### New Capabilities

- `go-db-cleanup`：Go 版待辦相關資料表的外鍵、id、時間格式、約束與索引要求。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-db-cleanup（新）
- Affected code（go-rewrite 分支）:
  - New: `cmd/rdbms/migrate/files/` 的待辦表重建 migration 與 Rust 舊資料 fixture 測試
  - Modified: `cmd/rdbms/migrate/migrate.go`（備份）、`database/repository/todo.go`、`todo_type.go`、`session.go`、`database/models/`、相關測試
  - Removed: none
