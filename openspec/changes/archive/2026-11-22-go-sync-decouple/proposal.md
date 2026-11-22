## Why

`go-todo-sync` 把同步服務掛在 `conversation.Service` 底下，沒有 Telegram 設定時同步不會啟動，手動觸發回 503。Rust 版只要資料庫存在就啟動同步迴圈（啟動後 5 分鐘第一輪），與 Telegram 無關。只用主控台管理待辦的情況下，Go 版的外部同步完全不會推送。

## What Changes

- 待辦同步服務改由 supervisor 管理，與 `conversation.Service` 並列：資料庫與設定可用時啟動（含尚未設定 Telegram），設定重新套用時依新設定重啟，接上共用關閉流程。
- 第一輪執行時間與間隔比照 Rust 版。
- 手動觸發在同步服務啟動後即可使用，不再依賴 Telegram。

## Non-Goals

- `POST /api/todo-connectors/suggest`（AI 建議 connector 設定），等設定頁前端搬到 Go 後再排。

## Capabilities

### New Capabilities

- `go-sync-decouple`：Go 版待辦同步的啟動不依賴 Telegram。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-sync-decouple（新）
- Affected code（go-rewrite 分支）:
  - Modified: services/todosync/（掛載點）、supervisor／cmd/server 的服務生命週期、cmd/server/wire.go 與測試
  - Removed: none
