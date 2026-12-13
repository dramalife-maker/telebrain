## Why

外部 AI 入口經 Tailscale Funnel 公開在網路上。擁有者不在電腦前時（例如懷疑鑰匙外流、Tailscale 出現漏洞），需要一個從 Telegram 就能立刻擋下所有外部 AI 的緊急開關，而且這個開關不能變成帳號被盜時的開門工具。

## What Changes

- 新增 Telegram 指令 `/lockdown`（僅管理員，沿用既有「非管理員的斜線指令一律丟棄」）：把所有使用中的外部 AI 改為暫停並記下暫停時間，鑰匙下一個請求起失效，不需重啟；回覆暫停了幾個。
- Telegram 只能關不能開；恢復只在設定頁「外部 AI 連線」：橫幅「已用 /lockdown 緊急暫停（最近一次時間）」，按鈕「恢復剛才暫停的 AI」與「知道了」。
- 設定頁照常可個別開啟、新增 AI；個別開啟會清掉該 AI 的暫停標記。
- `/lockdown` 不放進 `/help`；設定頁狀態卡與 README 說明此指令。
- `mcp_clients` 新增欄位 `lockdown_at`（直接修改尚未發布的 migration 1797300000，dev:dba 已審）。

## Non-Goals (optional)

見 design.md。

## Capabilities

### New Capabilities

- `external-ai-lockdown`: Telegram `/lockdown` 緊急暫停所有外部 AI，以及設定頁的恢復與標記清除。

### Modified Capabilities

（無）

## Impact

- 修改：`cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go`、`cmd/rdbms/migrate/files/schema.sql`、`domain/mcpclient`、`database/repository/mcp_client.go`、`domain/command`（新 Kind）、`services/conversation/commands.go`、`controllers/mcpclient`、`routers/console.go`、`views/js/settings/external-ai.js`、`README.md`、`CHANGELOG.md`。
- 已執行過 1797300000 的暫存或開發資料庫需刪除重建；正式環境未執行過。
