## Why

擁有者想在主場問「某群組這幾天在聊什麼」。現在 `inbox_summary_list` 只能用 `chat_id` 篩，而大腦拿不到群組的 `chat_id`，只能從這個工具自己列出的最新 50 筆裡找；安靜的群組會落在 50 筆外找不到，問「這幾天」也可能被別的群組擠掉。

## What Changes

- `inbox_summary_list` 加 `chat_title`：聊天標題包含這段文字就算（不分大小寫、去掉前後空白，比對去掉角括號後的標題）；聊天改過名時，任一份摘要的舊標題符合也算，該聊天的摘要都列出。
- 加 `since`、`until`：台灣時間的日期 `YYYY-MM-DD`（也收 `YYYYMMDD`），兩端都含，比對 `period_id` 開頭的日期（時段結束的那天）。格式不對、`since` 晚於 `until` 時回錯誤文字。
- 篩選後才套用 `limit`；符合的比列出的多時，最後一行說共幾筆、只列了最新幾筆。有篩選條件卻沒有符合時回「沒有符合條件的 inbox summary。」
- 工具說明寫出怎麼回答「某群組這幾天在聊什麼」：先用 `chat_title` 加 `since` 列出，再用 `inbox_summary_get` 讀。

## Non-Goals

- 直接搜尋群組原始訊息（之後另開規格）。
- 外部 MCP 入口照舊不提供這個工具。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-digest`：大腦可用聊天標題與日期範圍列出摘要。

## Impact

- `domain/inbox/summary_filter.go`（`SummaryFilter`、`PeriodDate`）、`services/inbox/summary.go`（`Summaries.List` 收篩選、回總數）、`services/mcp/inbox_tools.go`、`services/mcp/server.go`（參數與說明）。
- 測試：`domain/inbox/summary_filter_test.go`、`services/inbox/summary_filter_test.go`、`services/inbox/digest_content_test.go`、`services/mcp/inbox_tools_test.go`。
- 文件：`docs/subsystems/inbox.md`、`CHANGELOG.md`。
- resident session 沿用舊的工具 schema 時看不到新參數，要新 session 才看得到。
