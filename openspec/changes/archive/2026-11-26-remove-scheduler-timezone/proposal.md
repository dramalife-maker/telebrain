## Why

Go 版一律使用台灣時間（`database/models/settings.go` 的註解已標明 `Timezone` 是保留欄位），但設定頁「系統」分頁仍顯示可輸入的「時區」欄位，後端也還有一部分程式讀 `scheduler.timezone`。擁有者決定移除這個欄位，前端與後端都不再有可設定的時區。

## What Changes

- **BREAKING**：設定 JSON 移除 `scheduler.timezone`；設定 API 收到這個鍵時照既有的未知欄位規則拒絕。
- 設定頁移除「時區」輸入欄，以及設定摘要、提示文字中對 `scheduler.timezone` 的引用（改寫成「台灣時間」）。
- 前端所有讀 `savedConfig.scheduler.timezone` 的地方（排程、收件匣、狀態列、規劃頁）改用固定的 `Asia/Taipei`。
- 後端所有讀設定時區的地方（排程規則、行事曆、收件匣摘要時刻、心跳時段、待辦同步狀態、追蹤清單、排程草稿、`datetime_now`）改用固定的台灣時間；移除只為「時區設定無效」存在的錯誤分支（例如心跳的 `TimezoneInvalid`、「認不得的時區」）。
- 資料庫以新 migration 移除 `app_settings.scheduler_timezone` 欄位，`schema.sql` 同步。
- 契約測試 harness 不再寫入 `scheduler.timezone`。

## Impact

- 影響規格：`settings-sqlite-store`（新增固定台灣時間的要求；其他規格中「scheduler timezone／configured timezone」一律指台灣時間）。
- 影響程式：`domain/settings`、`database/models`、`database/repository/settings.go`、`cmd/rdbms/migrate`、`application/{schedule,calendar,inbox,scheduledraft,todosync}`、`controllers/{followup,testticks,todo}`、`services/heartbeat` 與 MCP `datetime_now`、`cmd/server` Wire、`views/`（`index.html`、`js/settings`、`js/schedule`、`js/inbox`、`js/shell/status.js`、`js/planning`）、`contract-tests/harness`、README、AGENTS.md。
- 資料庫：刪除一個欄位，執行前有既有的 `VACUUM INTO` 備份。
