## Context

- `services/scheduler`：
  - `scheduler.go` 的 `sendTo(ctx, chatID, threadID, ...)` 送訊息。
  - `agent.go` 用 `row.ThreadID` 組 agent session key、傳檔的目的地（第 88、152、165 行一帶）。
  - `followup.go` 同樣用 `row.ThreadID`（第 185–231 行一帶）。
- 主場話題的設定是 `chat.home_thread_id`；家用群組的設定是 `chat.group_id`。主聊天分類規則見 `configurable-home-thread` 主規格。

## Decisions

- 新增一個共用函式：

  ```go
  // ResolveThread 是排程實際送達的話題：送到家用群組、沒有話題（nil 或 0）且有設定主場話題時，改用主場話題。
  func ResolveThread(chatID int64, threadID *int64, groupID int64, homeThread *int64) *int64
  ```

- 排程與 followup 執行時，一開始就呼叫一次，算出實際話題。之後的 `sendTo`、session key、傳檔、錯誤訊息裡的 thread，全部用這個結果，不再直接讀 `row.ThreadID`。
- 設定在執行當下讀取。主場話題改了，下一次執行就會跟著改。
- 建立排程命令與編輯排程命令都把 `thread_id == 0` 正規化成 NULL；MCP `schedule_add` 走同一條建立命令。
- 不回填既有資料。

## Implementation Contract

- **行為**：見 spec delta。
- **驗收**：
  - 單元測試：`ResolveThread` 表格（家用群組＋0／nil＋有主場；明確話題；沒有主場；其他聊天）。
  - 排程測試：「Home group schedule without topic goes to the home thread」（送訊息與 session key）、followup 同樣情境。
  - 建立與編輯測試：thread 0 存成 NULL。
  - 契約測試（`GOWORK=off`）。
- **範圍**：只動排程與 followup 的目的地判斷和建立時的正規化。
