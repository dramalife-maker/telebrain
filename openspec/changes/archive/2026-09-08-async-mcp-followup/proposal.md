## Why

部分外部 MCP（例如非阻塞的 session／job 工具）交辦後需輪詢才知道進度。若 brain 在同一回合內 loop 輪詢，該 `(chat_id, thread_id)` 會一直 busy，使用者無法繼續對話。需要「交辦後結束回合、稍後自動查進度並回報，完成時再讓原 brain session 知道最終結果」的機制，且不得占用既有使用者排程（`schedules`／`schedule_*`）。

## What Changes

- 新增獨立的 followup 持久化與 runner：約每 5 分鐘觸發短命 agent 查進度（過程只打 Telegram；完成時 silent notify 原 conversation 的 brain session）。
- 新增 telebrain MCP 工具供 brain／followup agent 建立、取消、標完成（不進 `schedule_list`／設定頁排程 UI）。
- 更新內建 brain briefing：區分 `schedule_add`（使用者提醒／cron）與 followup（交辦後追進度）；引導交辦非阻塞 MCP 後建立 followup 並結束回合。
- Followup 觸發的短命 agent 採與排程 agent 相同的 hybrid MCP 附加策略（telebrain 內建 MCP + agent 自身 user-scope MCP），以便呼叫如 `get_status` 的外部工具。

## Capabilities

### New Capabilities

- `async-mcp-followup`: 獨立於 schedules 的延遲追蹤：建立、到期執行、進度 Telegram 回報、完成時對原 session silent notify、跨重啟持久化與放棄條件。

### Modified Capabilities

- `brain-briefing-settings`: 內建預設 briefing 須說明非阻塞 MCP 交辦後使用 followup（非 `schedule_add`），以及完成後原 session 會收到最終結果通知。
- `hybrid-user-mcp`: 將 hybrid 附加策略涵蓋 followup 觸發的短命 agent session（不僅排程 agent）。

## Impact

- Affected specs: `async-mcp-followup`（新）、`brain-briefing-settings`、`hybrid-user-mcp`
- Affected code:
  - New: `src/followup.rs`（或同等 runner 模組）、`src/db` 內 followups 表與 CRUD
  - Modified: `src/db/schema.sql`、`src/mcp/tools.rs`、`src/brain.rs`（silent notify／briefing）、`src/main.rs` 或 app wiring（掛 runner）、`src/scheduler.rs` 僅在共用時鐘迴圈時做最小掛載（不寫入 `schedules`）
  - Removed: （無）
