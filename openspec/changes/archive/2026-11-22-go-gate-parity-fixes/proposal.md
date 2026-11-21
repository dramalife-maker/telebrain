## Why

`go-task-close-topics` 驗收時，五號與自動安全審查列出幾處 Go 與 Rust 不一致或會外洩資訊的地方：未綁專案的工具閘門拒絕時沒有寫 audit log（Rust 有）、`/task` 送給新 session 的原句多了 `[chat_id=… thread=…]` 前綴（Rust 送原文）、`controllers/memory` 把內部錯誤文字直接回給 API 呼叫端。

## What Changes

- 未綁專案的工具閘門拒絕時寫入 audit log，欄位與 Rust 版相同。
- `/task` 在新 topic 自動執行的原始描述，改為與 Rust 版相同的文字（不加前綴）。
- `controllers/memory` 的錯誤回應不再包含內部錯誤文字，改為與 Rust 版相同的訊息；內部錯誤只寫日誌。順手檢查其他 controller 是否有同樣寫法，一併修正。

## Non-Goals

- 專案權限規則本身的收緊（唯讀專案的 execute、可寫專案的 MCP 白名單）：Rust 與 Go 行為相同，需使用者決定後另開規格。
- `SetSystemPrompt` 等回合結束才送、`/task` 無說明時不送空 prompt、擷取回合 45 秒逾時：保留 Go 現行做法。

## Capabilities

### New Capabilities

- `go-gate-parity-fixes`：Go 版工具閘門 audit log、`/task` 原句與 API 錯誤訊息需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-gate-parity-fixes（新）
- Affected code（go-rewrite 分支）:
  - Modified: services/brain/（工具閘門、`/task`）、controllers/memory/ 與其他有相同錯誤寫法的 controller
  - Removed: none
