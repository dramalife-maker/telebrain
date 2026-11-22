## Why

比對 Rust 與 Go 的 MCP 工具，Go 還缺心跳、非同步追蹤、時間工具、專案工具與送檔。這些都還沒有契約測試保護，Go 版搬移前先在 main 補上情境並在 Rust 版跑綠。

## What Changes

- 第十批契約測試，對應以下 Requirement：
  - `heartbeat`：全部（依間隔觸發並送主對話、活躍時段、`HEARTBEAT.md` 閘門與內容、主 session 忙碌時略過、共用並建立主 session、`HEARTBEAT_OK` 不轉送、不送佔位訊息、失敗只記日誌）。
  - `heartbeat-checklist-tools`：全部。
  - `async-mcp-followup`：全部。
  - `datetime-tools`：全部。
  - `agent-reply-channel`：「send_file accepts only files inside registered projects」。
  - MCP `project_list`、`project_propose`：依 Rust 版 `src/mcp/tools.rs` 的參數、回應與錯誤文字。
- 依時間觸發的心跳與追蹤，以縮短的間隔、設定的活躍時段與可控的假 agent 回應決定性驅動；無法在 90 秒內決定性完成的情境略過並記入 README。
- 擴充 harness：設定心跳間隔與活躍時段、寫入 `HEARTBEAT.md`、追蹤到期的觸發、讀取送出的檔案。

## Non-Goals

- 每日規劃、排程草稿、AI 建議 connector 設定、kiro agent（之後另排）。
- 排程範本（使用者決定不做）。
- 修改 Rust 程式。若發現 Rust 行為與 spec 不符，記錄並回報。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：新增第十批情境。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - New: contract-tests/ 下的第十批測試檔
  - Modified: contract-tests/ 的 harness、假 agent、README.md
  - Removed: none
