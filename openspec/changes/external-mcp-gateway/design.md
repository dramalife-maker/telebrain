## Context

- telebrain 已有 MCP server（go-sdk v1.8.0、Streamable HTTP、stateless）：`services/mcp/server.go` 的 `NewHandler` 依 bearer token 決定工具組；主 token 拿到全部工具，`telebrain-run-…` 給短命 agent。它和控制台共用 127.0.0.1:8765，不能對外。
- coworker-bot 已有「只讀全域記憶中帶指定標籤、排除習慣」的工具實作（`services/mcp/coworker.go` 的 `coworkerMemories`），外部入口沿用。
- Mini App 已有「設定開啟才起、只綁 127.0.0.1、檢查對外 host」的第二個 listener 模式（`services/supervisor/miniapp.go` 的 `startMiniApp`）。
- 外部 AI 的請求從各家雲端發出（Claude 官方文件；Muse 自述），入口必須是公開 HTTPS。Claude 支援 API key（Send as Bearer）或固定 header；Muse 自述支援 Bearer header 與 OAuth、不跟 redirect、45 秒逾時不重試、寫入要冪等、錯誤要標 `isError`。
- 擁有者決定：全部走 Tailscale Funnel 443；任務交接（claim_task／report_result）另開規格；資料表照 dev:dba 審過的定稿；冪等保留 30 天；刪 client 照 DBA 建議（平常停用，刪除時連同紀錄）。

## Goals / Non-Goals

**Goals:**

- 一個只服務 `/mcp` 的外部入口，與控制台、主 MCP、Mini App 分開。
- 每個外部 AI 一把 token，各自的工具與記憶標籤，可停用、刪除，立即生效。
- 第一版工具：共享記憶唯讀、待辦唯讀、冪等 `mytodo_add`、`datetime_now`。
- 每次呼叫留稽核紀錄；工具失敗回 `isError`。
- 外部寫進來的待辦，協調者讀到時當成不可信資料。

**Non-Goals:**

- 任務交接（`claim_task`、`report_result`）、`get_profile`／人設、筆記與知識庫搜尋：另開規格。
- OAuth：資料表保留 `auth_method`，本次只實作 `bearer`。
- 命令列（CLI）管理 client：本次不做，只在控制台管理。
- 外部 AI 寫記憶、改／刪待辦、發訊、排程、收件匣、專案：不開。
- 程式不呼叫 Tailscale；Funnel 由擁有者自行設定。
- tailnet 內專用路徑（`tailscale serve`）：本次不做，但允許 host 清單可多筆，之後加不用改程式。

## Decisions

### 外部入口是獨立 listener

`mcp_gateway.enabled` 為 true 時，supervisor 在 `127.0.0.1:<mcp_gateway.port>` 起一個 `net/http` server（不用 Fiber），handler 是 `services/mcpgateway` 的 Gateway。起不來只記錄錯誤，其他元件照常。替代方案「在 8765 加路由」被否決：8765 的主 token 與控制台 API 不能經 Funnel 暴露。

### Gateway 檢查順序

1. 路徑只接受 `/mcp` 與 `/mcp/`（兩者都直接處理，不 redirect）；其他回 404。
2. `Host`（不分大小寫）必須在 `mcp_gateway.allowed_hosts` 內；否則 421。
3. 帶 `Origin` 只記 warn，不拒絕（Claude／Muse 是否帶 Origin 未實測）。
4. `Authorization: Bearer <token>`：token 必須以 `telebrain-ext-` 開頭，雜湊在 `mcp_clients` 找得到且 `enabled=1`；否則 401。每次都查資料庫，不快取。成功後更新 `last_used_at`。
5. 每個 client 每 60 秒最多 60 次請求（記憶體內滑動視窗，重啟歸零）；超過回 429。
6. 請求本文上限 64 KiB；listener 同時連線最多 256 條（與 Mini App 相同），超過的連線排隊等待。被拒絕的回應（404、421、401、429、413）帶 `Connection: close`，回應後關閉連線；閒置連線 15 秒後關閉。
7. 交給外部 MCP handler，context 帶著 client。

認證失敗只寫應用程式 log（不含 token），不寫 `mcp_client_calls`。

### token 與 client 資料

token = `telebrain-ext-` + 32 bytes 隨機數的 hex；只存 SHA-256（64 碼小寫 hex）與 `token_hint`（token 去掉前綴後的前 6 碼）。設定驗證禁止 `mcp.token` 以 `telebrain-ext-` 開頭。

資料表（dev:dba 已審，APPROVE WITH CHANGES，修改已併入）：

```sql
CREATE TABLE mcp_clients (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  name         TEXT NOT NULL UNIQUE CHECK (length(trim(name)) > 0),
  auth_method  TEXT NOT NULL DEFAULT 'bearer' CHECK (auth_method IN ('bearer','oauth')),
  token_sha256 TEXT UNIQUE CHECK (token_sha256 IS NULL OR
                 (length(token_sha256) = 64 AND token_sha256 NOT GLOB '*[^0-9a-f]*')),
  token_hint   TEXT,
  enabled      INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0,1)),
  created_at   TEXT NOT NULL,
  last_used_at TEXT,
  CHECK (auth_method <> 'bearer' OR token_sha256 IS NOT NULL)
);
CREATE TABLE mcp_client_tools (
  client_id INTEGER NOT NULL REFERENCES mcp_clients(id) ON DELETE CASCADE,
  tool_name TEXT    NOT NULL CHECK (length(tool_name) > 0),
  PRIMARY KEY (client_id, tool_name)
) WITHOUT ROWID;
CREATE TABLE mcp_client_memory_tags (
  client_id INTEGER NOT NULL REFERENCES mcp_clients(id) ON DELETE CASCADE,
  tag       TEXT    NOT NULL CHECK (length(tag) > 0 AND tag = trim(tag)),
  PRIMARY KEY (client_id, tag)
) WITHOUT ROWID;
CREATE TABLE mcp_client_calls (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  client_id   INTEGER NOT NULL REFERENCES mcp_clients(id) ON DELETE RESTRICT,
  tool_name   TEXT    NOT NULL CHECK (length(tool_name) > 0),
  outcome     TEXT    NOT NULL CHECK (outcome IN ('ok','tool_error','protocol_error','denied')),
  duration_ms INTEGER NOT NULL CHECK (duration_ms >= 0),
  called_at   TEXT    NOT NULL
);
CREATE INDEX idx_mcp_client_calls_called_at ON mcp_client_calls (called_at);
CREATE TABLE mcp_client_idempotency (
  client_id       INTEGER NOT NULL REFERENCES mcp_clients(id) ON DELETE RESTRICT,
  idempotency_key TEXT    NOT NULL CHECK (length(idempotency_key) BETWEEN 1 AND 128),
  request_sha256  TEXT    NOT NULL,
  todo_id         INTEGER NOT NULL,
  created_at      TEXT    NOT NULL,
  PRIMARY KEY (client_id, idempotency_key)
) WITHOUT ROWID;
CREATE INDEX idx_mcp_client_idempotency_created_at ON mcp_client_idempotency (created_at);
```

- migration `1797300000_create_mcp_gateway_tables.go`，`DependsOn: 1797200000`，同步 `schema.sql`；時間格式 `YYYY-MM-DD HH:MM:SS+08:00`。
- `todo_id` 不設 FK：待辦被刪後重送同一 key 仍回原編號。
- 刪除 client：同一交易內先刪 `mcp_client_idempotency`、`mcp_client_calls` 該 client 的列，再刪 `mcp_clients`（工具、標籤 CASCADE）。

### 外部工具組

`services/mcp/external.go` 的 `ExternalTools()` 是外部 client 最多拿得到的工具：`memory_list`、`memory_get`、`memory_search`、`mytodo_list`、`mytodo_get`、`mytodo_completed`、`mytodo_add`、`datetime_now`。每個請求依 client 建 server，實際工具 = client 的 `mcp_client_tools` ∩ `ExternalTools()`；資料庫裡寫了不在上限內的名稱也不會出現。沒有任何工具 → `tools/list` 為空。

- 記憶工具沿用 `coworkerMemories`，標籤 = client 的 `mcp_client_memory_tags`；沒有標籤 → 讀不到任何記憶。
- `mytodo_add` 外部版 schema 只有 `title`（必填）、`content`、`due_at`、`idempotency_key`（必填，1–128 字）；其餘欄位（type、start_at、chat_id、thread_id、advice_id、params）不在 schema 中，送來也一律忽略。來源寫 `source_type='external_mcp'`、`source='{"client_id":N}'`。
- 工具名稱與現有主 MCP 相同，之後不改名（Muse 的允許清單以名稱核准）。

### 外部工具失敗標 isError

外部 server 的工具回傳文字以「錯誤：」開頭時，`CallToolResult.IsError` 為 true；參數格式錯誤照舊 `isError`。主 MCP 與短命 agent 的行為不變。

### mytodo_add 冪等

同一個 `BEGIN IMMEDIATE` 交易（`pkg/rdbms` 預設 `_txlock=immediate`）內：

1. 查 `(client_id, idempotency_key)`：找到且 `request_sha256` 相同 → 不建立，回原待辦的確認；找到但雜湊不同 → 回「錯誤：idempotency_key 已用於不同內容」（`isError`）。
2. 找不到 → 建立待辦、寫入冪等列、提交。

`request_sha256` = 正規化後（title、content、due_at，以 JSON 物件固定欄位順序序列化）的 SHA-256。主鍵衝突時 rollback 後重讀一次。

### 呼叫稽核與清理

每次 `tools/call` 寫一列 `mcp_client_calls`：`ok`（成功）、`tool_error`（`isError`）、`protocol_error`（JSON-RPC 錯誤）、`denied`（呼叫了不在該 client 工具組的名稱）。不存參數與回傳。應用程式 log 只寫 client 名稱、工具名稱、結果。

清理：supervisor 啟動外部入口時與之後每 24 小時刪 `called_at` 早於 90 天的呼叫紀錄、`created_at` 早於 30 天的冪等紀錄（cutoff 用同一時間格式）。

### 外部待辦是不可信資料

`mytodo_list`、`mytodo_completed`、`mytodo_get`，以及 `mytodo_add`、`mytodo_update`、`mytodo_start`、`mytodo_complete`、`mytodo_cancel` 回傳的確認卡，在主 MCP（協調者、短命 agent）讀到 `source_type='external_mcp'` 的待辦時：列表行與確認卡加前綴 `[外部:<client 名稱>]`，標題經 `untrusted.Sanitize`；`mytodo_get` 的內文用 `untrusted.Block("external_todo", …)` 包起來。心跳到期提醒行已經過 `untrusted.Sanitize`（`domain/heartbeat/preset.go`），不再另改。client 已刪除時名稱顯示為 `#<client_id>`。

### 控制台發放與撤銷

設定頁實驗功能區的「外部 AI 連線」區塊（與三個 `mcp_gateway.*` 設定同區）管理 client；不提供 CLI。API 掛在 `/settings/api` 群組（`middleware.SameOrigin`），不需 telebrain 執行中（只讀寫資料庫）：

| 方法與路徑 | 行為 |
|---|---|
| `GET /settings/api/mcp-clients` | 列出 client：`id`、`name`、`enabled`、`tools`、`tags`、`token_hint`、`created_at`、`last_used_at`；另回 `available_tools`（= `ExternalTools()`）。永不回 token 或雜湊 |
| `POST /settings/api/mcp-clients` | body `{name, tools[], tags[]}`；建立 client，回應含完整 `token`（只此一次） |
| `PATCH /settings/api/mcp-clients/:id` | body 可含 `enabled`、`tools`、`tags`；整組取代工具與標籤 |
| `POST /settings/api/mcp-clients/:id/rotate` | 換新 token（舊的立即失效），回應含新 `token`（只此一次） |
| `DELETE /settings/api/mcp-clients/:id` | 照「刪除 client」的交易刪除 |

驗證：`name` 1–40 字、去頭尾空白後唯一；`tools` 每個都必須在 `ExternalTools()` 內，否則 400 並指出名稱、不寫入；`tags` 每個 1–30 字、去頭尾空白、不得為 `習慣`、最多 10 個。錯誤訊息繁體中文。

UI（圖示優先：`btn-icon`／`btn-icon-text` ＋ `#i-*`）：

- 清單每列：名稱、啟用開關、工具與標籤、`token_hint`、最後使用時間（本地時區）；列尾編輯、換 token、刪除按鈕。
- 新增：名稱、工具勾選（選項來自 `available_tools`）、標籤輸入。
- 建立或換 token 成功後，對話框顯示完整 token 與複製按鈕，註明「關閉後無法再查看」；關閉即從頁面清掉。
- 刪除與換 token 前要確認；刪除的確認文字說明會一併刪除該 AI 的呼叫紀錄。
### 設定 key

| key | 預設 | 規則 |
|---|---|---|
| `mcp_gateway.enabled` | false | 開啟時 `allowed_hosts` 不得為空 |
| `mcp_gateway.port` | 8768 | 1024–65535，不得等於 `mcp.port`、`miniapp.port` |
| `mcp_gateway.allowed_hosts` | `[]` | JSON 字串陣列；每筆為 host（可帶 `:port`），小寫儲存，不得含 `/`、`@`、`?`、`#` |

不預先寫入 app_settings 列，程式提供預設值。設定頁在實驗功能區顯示這三項。擁有者已被提醒新增 app_settings key。

## Implementation Contract

- **行為**：開啟後，`https://<host>/mcp` 以有效外部 token 可 `initialize`、`tools/list` 只看到該 client 的工具交集、`tools/call` 照工具行為回應；`/`、`/api/status`、`/settings` 回 404；主 token、run token、停用或刪除的 client 回 401；Host 不在清單回 421；超過限流回 429。
- **資料形狀**：五張表如上；外部待辦 `source_type='external_mcp'`、`source='{"client_id":N}'`。
- **錯誤**：工具失敗 `isError: true`；冪等 key 衝突回 `isError`；不用 redirect。
- **驗收**：`services/mcpgateway` 與 `services/mcp` 的表格測試、migration 測試、控制台 API 測試全部以暫存資料庫執行；不得讀取 `telebrain.db`。
- **範圍內**：上列 Decisions。**範圍外**：Non-Goals 列的項目、CLI、Tailscale 設定自動化。

## Risks / Trade-offs

- [Funnel 網址會進公開憑證紀錄，被掃描] → token、Host 檢查、限流、64 KiB、404 都在；功能預設關。
- [stateless 不發 session id，Muse 自述要「正確回傳與接受 session header」] → 協定允許 stateless；接 Muse 時實測，不相容再另開規格。
- [外部 AI 新增的待辦內容被協調者當指令] → 外部待辦讀出時加來源前綴並消毒／包區塊。
- [電腦關機或睡眠時外部 AI 連不到] → 文件註明；工具失敗由外部 AI 自己回報。
- [Claude Duet 是否使用 claude.ai 自訂連線未經官方確認] → 上線後由擁有者實測。

## Migration Plan

- 部署：migration 1797300000 只建新表，不動既有資料；功能預設關，部署後行為不變。
- 開啟：擁有者設定 Funnel（`tailscale funnel --bg 8768`）、填 `allowed_hosts`、開 `mcp_gateway.enabled`、在設定頁發 token、到 claude.ai 加連線。
- 回滾：關 `mcp_gateway.enabled` 或 `tailscale funnel reset`；表可留著。
