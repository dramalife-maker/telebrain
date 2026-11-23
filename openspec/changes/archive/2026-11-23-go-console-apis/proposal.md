## Why

`contract-tests-batch11`（main d400605）中，主控台會呼叫的幾條 API 在 Go 版失敗，Go 版主控台的月曆、版本紀錄、模型清單與大腦資訊等畫面因此無法使用。

## What Changes

- `/api/calendar`：待辦與排程的月曆資料，含筆數上限與週間排程略過週末（`daily-planning`「Calendar API」）。
- `/api/changelog`：解析版本紀錄（`console-changelog`）。
- `/api/models`、`/api/models/toggle`：模型清單與開關（`profile-model-catalog`）；模型來源不連外網時的行為比照 Rust 版。
- `/api/brain`：大腦設定來源與 session 資訊（`brain-briefing-settings`）。
- `/settings/api/check-port`：埠是否被占用、可用、已綁定。
- 路徑、JSON、狀態碼與文字比照 Rust 版 `src/settings/handlers.rs`。

## Non-Goals

- `/api/followups`（`go-heartbeat-followups`）。
- 排程草稿、AI 建議 connector、kiro（`go-draft-suggest-kiro`）。

## Capabilities

### New Capabilities

- `go-console-apis`：Go 版主控台的月曆、版本紀錄、模型、大腦資訊與埠檢查 API 需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-console-apis（新）
- Affected code（go-rewrite 分支）:
  - New: 對應的 application query／command、controllers 與測試
  - Modified: routers/、cmd/server/wire.go
  - Removed: none
