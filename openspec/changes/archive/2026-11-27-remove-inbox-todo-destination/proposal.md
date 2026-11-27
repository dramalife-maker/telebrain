## Why

擁有者決定移除「收件匣待辦目的地」：收件匣確認加入的待辦一律寫進本地 mytodo，要同步到外部工具時改用待辦同步連結器（`todo-sync-connectors`）。

目前正式設定是 `mytodo`，沒有設定任何連結器，`mcp_agent` 也沒人在用。`mcp_agent` 這條路徑有自己的一次性 agent session、權限閘門與 Bearer token。另外 `services/inbox/mcpsink.go` 的 `destinationGate` 不認得 claude-agent-acp 0.112 的 `<server>: <tool>` title 格式，這是 acp-permission-title-server-colon 留下、還沒修的問題，移除這個功能後就一併消失。

## What Changes

- **BREAKING**：設定移除 `inbox.todo_destination`、`todo_mcp_name`、`todo_mcp_url`、`todo_mcp_token`、`todo_instruction`。設定 API 收到這些鍵時，照既有的未知欄位規則拒絕。
- 收件匣的「加入待辦」，從 Telegram 按鈕、控制台或候選確認發起，一律走 mytodo sink。
- 刪除 `mcp_agent` sink（`services/inbox/mcpsink.go`）、它的權限閘門、prompt、token 遮罩與相關驗證。
- 設定頁移除「收件匣待辦目的地」區塊。
- 資料庫以新 migration 刪除 `app_settings` 的 `inbox_todo_destination`、`inbox_todo_mcp_name`、`inbox_todo_mcp_url`、`inbox_todo_mcp_token`、`inbox_todo_instruction`，`schema.sql` 同步。
- 契約測試移除 `Test_Inbox_TodoDestination_McpAgent`，保留 mytodo marker 測試。
- 已經存在、ref 指向外部的舊待辦紀錄不動。

## Impact

- 影響規格：`inbox-todo-destination`、`go-inbox-todo-destination`。`contract-tests` 第九批與 `go-inbox-advice` 裡提到 `mcp_agent` 的文字是當時的歷史描述，不在本次修改。
- 影響程式：`domain/settings`（config、secrets、validate）、`database/models`、`database/repository/settings.go`、`cmd/rdbms/migrate`、`services/inbox`（sink、mcpsink）、`application/common/query/get_settings.go`、`views/`（index.html、settings/form.js、readfirst.js）、`scripts/test-views.cjs`、`contract-tests/`、README、AGENTS.md、`docs/design/go-inbox-db.md`。
