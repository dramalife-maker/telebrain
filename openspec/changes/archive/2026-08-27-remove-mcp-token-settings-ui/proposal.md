## Why

`mcp.token` 是 telebrain process 自己起的本地 MCP server 與其 spawn 出的 agent CLI 之間的內部認證（僅限 localhost 的 `Authorization: Bearer`），使用者從不需要手動把它填到任何外部工具。但目前 `Config::masked()`（`src/config.rs`）只遮罩 `chat.token`，`mcp.token` 完全以明文透過 `GET /settings/api/config` 回傳，且 `src/settings/page.html` 把它做成可自由編輯的文字框。使用者因此能看到、修改、甚至外洩這組不該接觸的內部金鑰，而手動改壞它會讓本機 agent 呼叫 MCP server 失敗。

## What Changes

- `Config::masked()` 一併把 `mcp.token` 換成遮罩值（不論原值是否為空），涵蓋 `GET /settings/api/config` 的 `store`、`template`、`invalid` 三種回應路徑。
- `Config::keep_masked_secrets()` 收到遮罩值時，一併從既有設定還原 `mcp.token`（比照現有 `chat.token` 的還原邏輯）。
- 新增「無既有設定列時，若送來的 `mcp.token` 仍是遮罩值，伺服器自動產生一組新 token 再寫入」的邏輯（首次設定情境），取代目前只在 `first_run_template()` 產生亂數但從不驗證會被實際採用的作法。
- `src/settings/page.html` 拿掉 `mcp.token` 的可視輸入框與 label；改用一個不顯示、使用者不可編輯的欄位（沿用 GET 回傳的遮罩值）原樣回送給 PUT，維持既有的遮罩往返機制。
- `Config::first_run_template()` 不再產生亂數 `mcp.token`（改為空字串），token 產生邏輯集中到儲存流程的唯一產生點。

## Non-Goals (optional)

（design.md 涵蓋範圍與排除項目，此處留空）

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`: `GET /settings/api/config` 的 secret 遮罩範圍從僅 `chat.token` 擴大為同時涵蓋 `mcp.token`；「first-run template 內含產生好的 MCP token」需求改為「MCP token 一律遮罩、由伺服器內部管理」；新增「無既有設定時，儲存流程需在驗證前自動產生 MCP token」需求。

## Impact

- Affected specs: `settings-web-ui`
- Affected code:
  - Modified:
    - src/config.rs
    - src/settings/handlers.rs
    - src/settings/page.html
    - src/settings/tests.rs
  - New: （無）
  - Removed: （無）
