## Why

目前只有排程（schedule）能讓 bot 主動做事，但排程每次開全新 session、一定產出結果，無法「定時叫醒主對話、沒事就靜默」。仿 OpenClaw 的 heartbeat：定期喚醒主對話的 agent，讀 `HEARTBEAT.md` 待辦清單自行判斷，有事才通知，沒事不打擾。

## What Changes

- 新增心跳：背景迴圈依設定間隔對主對話（`config.chat.hello_destination()`）執行一輪 prompt。
- 心跳 prompt 內嵌 brain workdir 根目錄 `HEARTBEAT.md` 的內容；檔案不存在、空白或只有標題與空清單項目時整輪跳過（同時作為開關）。
- 該 chat 的 session 忙碌時跳過本次；沒有存活 session 時沿用既有 `ensure_slot`（resume 或開新）並登記進 `SessionRegistry`，後續使用者訊息接在同一 session。
- 回覆去空白後含 `HEARTBEAT_OK` 且剩餘文字 ≤ 300 字元則吞掉，其餘照常發到主對話；心跳輪不送佔位訊息。
- 新增 heartbeat 設定存 SQLite：`enabled`（預設 false）、`interval`（預設 30 分鐘）、`active_hours`（`HH:MM-HH:MM`，沿用 `scheduler.timezone`，支援跨夜，省略＝全天）。
- 設定頁新增「心跳」區塊（enabled／間隔／時段）。
- 失敗只記 log，不通知、不重試；錯過的 tick 不補跑。
- 新增 MCP 工具 `heartbeat_list`／`heartbeat_add`／`heartbeat_remove`，讓主對話 brain（只有 MCP 工具、沒有檔案工具）能經由聊天管理 `HEARTBEAT.md` 的清單項目。
- 預設 briefing 新增一段語意說明：沒有固定時間點、需持續留意的事用 `heartbeat_add`，有固定時間點的事用 `schedule_add`，要停止追蹤用 `heartbeat_remove`。

## Non-Goals

- 多 chat 心跳、per-chat 開關。
- 清除 `HEARTBEAT_OK` 輪次的上下文（已知風險：每日約 48 輪累積在主 session）。
- 修改 scheduler 或既有排程行為。
- 強制 bypass 權限；心跳沿用主對話原本的權限模式。
- 給 brain 任何通用檔案讀寫工具；README 中「brain 不讀檔、不改檔」的說明維持不變，三個心跳工具只是固定到 `HEARTBEAT.md` 清單項目的窄口。

## Capabilities

### New Capabilities

- `heartbeat`: 週期性喚醒主對話 agent、讀 `HEARTBEAT.md`、靜默 `HEARTBEAT_OK` 的行為與跳過條件。

- `heartbeat-checklist-tools`: brain 以 MCP 工具列出、新增、移除 `HEARTBEAT.md` 清單項目，以及預設 briefing 對這些工具的使用時機說明。

### Modified Capabilities

- `settings-sqlite-store`: `app_settings` 新增 heartbeat 欄位並 round-trip；設定頁存檔不得重置未送出的 heartbeat 值。
- `settings-web-ui`: 設定頁新增心跳區塊。

## Impact

- 新增 `src/heartbeat.rs`；`src/main.rs` 與 scheduler 並列啟動迴圈。
- `src/brain.rs`：新增心跳專用的單輪執行入口（不送佔位訊息、可靜默）；預設 briefing 新增心跳工具的使用時機說明。
- `src/mcp/tools.rs`：新增 `heartbeat_list`／`heartbeat_add`／`heartbeat_remove`，加入 `TOOL_NAMES` 與 `permission_titles` 白名單；`src/main.rs` 注入 `HEARTBEAT.md` 路徑。
- `src/config.rs`、`src/db/schema.sql`、`src/db/settings.rs`、`src/db/store.rs`：heartbeat 設定與欄位遷移。
- `src/settings/page.html`、`src/settings/handlers.rs`：心跳區塊與存檔。
- 測試、`CHANGELOG.md`、`README.md`。
