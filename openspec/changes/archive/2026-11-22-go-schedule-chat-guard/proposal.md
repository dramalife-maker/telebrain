## Why

`go-schedules` 驗收時，自動安全審查指出：主控台 `PUT /api/schedules/{id}` 與大腦的 `schedule_edit` 修改 `chat_id` 時不檢查允許名單（建立時有檢查），可以把排程改送到未允許的聊天。Rust 版同樣只檢查非空，屬共同缺口；主控台只收 loopback 同源請求，風險低。Rust 即將由 Go 取代，只在 Go 補上。

另外，`go-attachments` 驗收時發現一般對話（非排程）的回覆檔案 Go 仍只轉成「已傳送檔案」文字，Rust 會真的送出檔案；改動小，一併放在這份。

## What Changes

- 一般對話的 agent 回覆帶檔案時，以 `Messenger.SendFile` 送出檔案，行為與失敗處理比照 Rust 版。
- 修改排程的 `chat_id`／`message_thread_id` 時，套用與建立時相同的允許名單檢查；不在名單內時拒絕並回與建立時相同的錯誤，不寫入。

## Non-Goals

- 修改 Rust 版。

## Capabilities

### New Capabilities

- `go-schedule-chat-guard`：Go 版修改排程目標聊天時的允許名單檢查。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-schedule-chat-guard（新）
- Affected code（go-rewrite 分支）:
  - Modified: application/schedule/（edit command）、controllers/schedule/、services/mcp/ 的 `schedule_edit` 與測試
  - Removed: none
