## Why

`go-schedule-chat-guard` 讓修改排程目標時一律檢查允許名單，但大腦的 MCP `schedule_add` 建立排程時仍不檢查（Rust 同；只有主控台建立會檢查）。大腦可以建立送往未允許聊天的排程，與修改時的限制不一致。

## What Changes

- `schedule_add` 建立排程時套用與主控台建立相同的允許名單檢查；不允許時回相同錯誤，不寫入。

## Non-Goals

- 修改 Rust 版。

## Capabilities

### New Capabilities

- `go-schedule-add-guard`：Go 版大腦建立排程時的允許名單檢查。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-schedule-add-guard（新）
- Affected code（go-rewrite 分支）:
  - Modified: application/schedule/（create command）、services/mcp/ 的 `schedule_add` 與測試
  - Removed: none
