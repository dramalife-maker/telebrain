## Why

`go-heartbeat-followups` 驗收時，自動安全審查指出三點，Rust 現況也一樣：
- `followup_add` 不檢查聊天允許清單（`schedule_add` 有檢查），短命 agent 可以把 followup 指到任何聊天。
- `followup_complete` 沒有綁定正在執行的那筆 followup，任何 session 都能拿別的 id 結案，結案摘要還會送進常駐大腦。
- 短命 agent（排程、followup）的工具白名單包含 `heartbeat_add`／`heartbeat_remove`、`followup_add`／`followup_cancel`，可能被用來持續改寫 `HEARTBEAT.md` 或自我延續。

Go 版即將取代 Rust，這些缺口在 Go 補上。

## What Changes

- `followup_add` 套用與排程建立相同的聊天允許清單檢查（共用 `go-schedule-chat-guard` 的 guard）。
- `followup_complete` 只接受目前執行中 followup 的執行 token：每次啟動短命 agent 時發一個 token，只有持有它的 session 能結案自己的 followup。結案摘要送進常駐大腦時，標記為不可信內容並經共用 sanitize。
- 短命 agent session 的工具白名單縮小為 `send_message`、`followup_complete`（限 followup 回合）與唯讀工具；`heartbeat_*`、`followup_add`／`followup_cancel`、排程寫入類工具不開放。常駐大腦的工具不受影響。

## Non-Goals

- 修改 Rust 版。
- 常駐大腦的工具權限。

## Capabilities

### New Capabilities

- `go-short-lived-agent-hardening`：Go 版短命 agent 的追蹤與工具權限限制。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-short-lived-agent-hardening（新）
- Affected code（go-rewrite 分支）:
  - Modified: application/followup、services/scheduler（短命 agent 啟動與 token）、services/mcp（工具白名單、followup 工具）、services/brain（結案通知 sanitize）與測試
  - Removed: none
