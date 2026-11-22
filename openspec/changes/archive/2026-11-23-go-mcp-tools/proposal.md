## Why

`contract-tests-batch10` 中，時間工具、專案工具與送檔的測試在 Go 版失敗：Go 沒有 `datetime_now`／`datetime_convert`／`datetime_add`、`project_list`／`project_propose`、`send_file`。`go-inbox-advice-thread` 驗收時，自動安全審查另外提了兩點權限判斷的強化，一併處理。

## What Changes

- MCP 工具：`datetime_now`、`datetime_convert`、`datetime_add`（`datetime-tools` 全部）；`project_list`、`project_propose`；`send_file`（`agent-reply-channel`「send_file accepts only files inside registered projects」）。參數、回應、錯誤文字與內建 MCP 白名單比照 Rust 版 `src/mcp/tools.rs`。
- 安全強化：
  - `services/agent/acp/ask.go` 判斷權限請求的路徑時，遇到 `file_path`／`path`／`Path` 以外、看起來像路徑的欄位，就把該請求標記為不安全。
  - `services/brain/advice.go` 的 `adviceReadGate`，只有 Kind 為 other、而且沒有 Command 也沒有 Paths 時，才依工具標題放行。

## Non-Goals

- 心跳與非同步追蹤（`go-heartbeat-followups`）。

## Capabilities

### New Capabilities

- `go-mcp-tools`：Go 版時間、專案、送檔 MCP 工具需與 Rust 版一致，並收緊權限請求的路徑與標題判斷。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-mcp-tools（新）
- Affected code（go-rewrite 分支）:
  - New: services/mcp 的 datetime、project、send_file 工具與測試
  - Modified: services/agent/acp/ask.go、services/brain/advice.go、services/mcp 白名單、cmd/server/wire.go
  - Removed: none
