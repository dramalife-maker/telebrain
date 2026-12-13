## Why

擁有者要讓外部 AI（先 Claude／Claude Duet，之後 Meta Muse 等）透過 MCP 讀到 telebrain 裡指定要分享的資料，換哪個 AI 都不用重教一次。現有 `/mcp`（127.0.0.1:8765）的主 token 拿得到發訊、排程、收件匣等全部工具，不能直接對外；外部 AI 的請求從各家雲端發出，需要一個公開 HTTPS 入口，所以要另開一個只給外部用、工具很窄的入口。

## What Changes

- 新增外部 MCP 入口：另一個只綁 127.0.0.1 的 listener（預設 8768），只服務 `/mcp`，由 Tailscale Funnel 公開成 `https://<機器>.<tailnet>.ts.net/mcp`。檢查 Host、bearer token、每個 client 的限流與請求大小。
- 每個外部 AI 一把 `telebrain-ext-…` token（只存 SHA-256），各自設定可用工具與可讀記憶標籤，可單獨停用或刪除，停用立即生效。
- 第一版工具（與程式內建上限取交集）：`memory_list`、`memory_get`、`memory_search`（只讀帶指定標籤的全域記憶、排除習慣）、`mytodo_list`、`mytodo_get`、`mytodo_completed`、`mytodo_add`（只能新增無類型待辦、須帶 idempotency key）、`datetime_now`。
- 工具執行失敗在外部入口回 `isError: true`。
- 每次呼叫記一筆稽核紀錄（不含參數與回傳），保留 90 天；冪等紀錄保留 30 天。
- 外部 AI 建立的待辦標記來源 `external_mcp`，協調者讀到時當成不可信資料。
- 設定頁新增「外部 AI 連線」區塊：新增、編輯工具與標籤、啟用／停用、換 token、刪除；token 只在建立或更換時顯示一次。
- 新增設定 `mcp_gateway.enabled`（預設關）、`mcp_gateway.port`、`mcp_gateway.allowed_hosts`。
- 新增資料表 `mcp_clients`、`mcp_client_tools`、`mcp_client_memory_tags`、`mcp_client_calls`、`mcp_client_idempotency`（dev:dba 已審）。

## Non-Goals (optional)

見 design.md 的 Goals / Non-Goals。

## Capabilities

### New Capabilities

- `external-mcp-gateway`: 外部 AI 用的 MCP 入口——client 與 token、Host／token／限流檢查、工具白名單、稽核與冪等紀錄、外部待辦的來源與不可信標記、控制台管理與設定。

### Modified Capabilities

（無）

## Impact

- 新程式：`domain/mcpclient`、`services/mcpgateway`、`services/mcp/external.go`、控制台 API controller 與設定頁前端（`views/`）、migration `cmd/rdbms/migrate/files/1797300000_create_mcp_gateway_tables.go`、`cmd/rdbms/migrate/files/schema.sql`。
- 修改：`services/supervisor`（啟動第二個 listener）、`domain/settings`（三個設定 key、`mcp.token` 不得用 `telebrain-ext-` 前綴）、`application/todo`（新的來源種類）、`services/mcp/todo_tools.go`（外部待辦讀出時包成不可信資料）、`routers/console.go`（`/settings/api/mcp-clients`）、`cmd/server/wire.go` 與 `wire_gen.go`。
- 文件：`AGENTS.md`、`README.md`、`CHANGELOG.md`。
- 外部依賴：擁有者自行設定 Tailscale Funnel；程式不呼叫 Tailscale。
