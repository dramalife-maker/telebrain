## Context

- 控制台與 MCP 共用 `mcp.host:mcp.port`（預設 127.0.0.1:8765／8766）。`routers/console.go` 以 fiber v3 掛 `/api/*`，用 `middleware.SameOrigin` 擋跨來源。
- 控制台的處理函式包在 `handler.ResponseHandler`、`BodyHandler`、`EmptyHandler`、`QueryHandler` 裡，可直接重用到第二個 fiber app。
- Bot token 在 `chat.token`，擁有者是 `chat.admin_id`。
- Telegram Mini App 的 `initData` 驗證：
  - `secret_key = HMAC_SHA256(key="WebAppData", msg=bot_token)`
  - `hash = hex(HMAC_SHA256(key=secret_key, msg=data_check_string))`
  - `data_check_string` 是**除 `hash` 以外的所有欄位（包含 `signature`）**：先 URL 解碼，依 key 排序，以 `key=value` 用 `\n` 串接。只有第三方 Ed25519 驗證才排除 `signature`，本專案不用那一種。
  - 測試向量必須含 `signature` 欄位。
- `Telegram.WebApp.initData` 在 Mini App 開著的期間不會變，所以通行證過期後不能再用它換新（`auth_date` 早已超過時限）。
- 擁有者另一個限制：新增 app_settings 鍵前要先提醒。2026-12-06 已同意新增三個鍵。

## Goals / Non-Goals

**Goals:**
- 外部只能碰到 Mini App 的檔案與白名單 API。
- 只有擁有者本人、從 Telegram 開啟才能取得通行證。
- 通行證短效、只在記憶體。
- 預設關閉。

**Non-Goals:** 手機畫面、cloudflared 管理、即時推播、其他頁面。

## Decisions

### 設定

新區塊 `miniapp`：

- `enabled bool`：預設 false。
- `port uint16`：預設 8767。
- `public_url string`：預設空字串。

驗證規則：

- `port` 不可等於 `mcp.port`，範圍 1024–65535。
- `public_url` 空，或以 `https://` 開頭的合法 URL（不可帶查詢字串或片段）。
- `enabled=true` 時 `public_url` 必填，且 `chat.token`、`chat.admin_id` 必須已設定，否則驗證錯誤「啟用手機 Mini App 需要先設定對外網址與 Telegram bot」。

套用設定時依新值重啟或停止第二個伺服器（比照控制台伺服器的套用流程）。

### 第二個伺服器

- 只綁 `127.0.0.1:<port>`，不讀 `mcp.host`，不得綁到其他介面。
- 路由只有兩組：
  - 靜態：`/` → `views/mini/index.html`；`/mini/*` → `views/mini/`；`/shared/*` → `views/js/shared/`。內嵌方式比照控制台。
  - API：`/mini/api/*`。
  - 其他路徑一律 404，不轉給控制台。
- 回應標頭：
  - `Cache-Control: no-store`（API）。
  - `X-Content-Type-Options: nosniff`。
  - `Referrer-Policy: no-referrer`。
  - `Content-Security-Policy`：`default-src 'self'; script-src 'self' https://telegram.org; img-src 'self' data: blob:; connect-src 'self'; base-uri 'none'; object-src 'none'; form-action 'none'; frame-ancestors https://web.telegram.org`。
  - 不設 `X-Frame-Options`，會擋掉 web.telegram.org。
- 請求 body 上限 64KB；只接受 `application/json`。
- 第二個伺服器啟動失敗（例如 port 被占）不影響主程式，在狀態與日誌裡回報。

### 身分驗證與通行證

`POST /mini/api/session`，body `{init_data}`：

1. 解析 query string，取出 `hash`，照上面的規則組 `data_check_string`，用 `chat.token` 算 HMAC，以 `hmac.Equal` 常數時間比對。下列情況一律拒絕：解析錯誤、重複的 key、缺少 `hash`、缺少 `user`、`user.id` 不是數字。
2. `auth_date` 距今不得超過 5 分鐘，也不得在未來超過 1 分鐘。
3. `user` JSON 的 `id` 必須等於 `chat.admin_id`。
4. 通過後產生 32 bytes 隨機通行證（base64url），回傳 `{token, expires_at}`，有效 1 小時。
   - 伺服器只存 SHA-256 雜湊與到期時間，存在記憶體 map，上限 20 張，超過就刪最舊的。
   - telebrain 重啟、開關關閉、`chat.token` 或 `chat.admin_id` 變更時全部清空。
5. 任何一步失敗都回 401 `{ok:false,error:"驗證失敗"}`，不透露是哪一步失敗；日誌記錄原因（不記錄 initData 原文與 hash）。

其他 `/mini/api/*` 需要 `Authorization: Bearer <token>`：

- 缺少、錯誤或過期時回 401。

續期（取代原本「過期用 initData 換新」的想法，那個做法行不通）：

- `POST /mini/api/session/refresh`：帶有效的通行證，換一張新的、有效 1 小時的通行證，舊的立刻作廢。
- 每一串續期都記住最初用 initData 登入的時間，從那時起最多 8 小時；超過就回 401，前端顯示「請關閉後重新打開 Mini App」。
- 前端在通行證剩不到 10 分鐘時自動續期。

通行證只放在前端的記憶體變數裡：

- 不得出現在 URL、localStorage、sessionStorage。
- 圖片用帶 header 的 fetch 取得，再以 `blob:` URL 顯示，不得用 `?token=`。

### 頻率限制與存取日誌

- `/mini/api/session`：
  - 同一來源 IP 每分鐘最多 10 次。來源 IP 取 `CF-Connecting-IP`，沒有時用連線位址；可以信任這個標頭，是因為監聽只在 loopback、只有 cloudflared 會連進來。
  - 全部來源合計每分鐘最多 30 次。
  - IP 計數表上限 1000 筆，超過就淘汰最舊的。
- `/messages`、`/session/reset`（會啟動 AI）：每張通行證每分鐘最多 10 次。
- 其他 API：每張通行證每分鐘最多 120 次。
- 超過回 429。

### 錯誤內容與連線保護

- 第二個伺服器上所有 5xx 回應的 body 一律換成 `{ok:false,error:"伺服器錯誤"}`，詳細錯誤只寫日誌。
- `Host` 標頭必須等於 `public_url` 的 host，否則回 421；測試時可以注入允許的 host。這可以擋本機其他程式與 DNS rebinding。
- 伺服器要設定 read-header、read、write、idle 逾時，以及同時連線上限。
- 開關關閉時關掉既有連線。
- 每個請求寫一行日誌：時間、方法、路徑、狀態、來源 IP，不記 body。

### 白名單 API

`/mini/api/<path>` 對應控制台 `/api/<path>`，重用同一個處理函式與 `RequireRunning` 中介層。只註冊下列路由：

| 方法 | 路徑 |
|---|---|
| GET | `/calendar` |
| GET | `/todos`、`/todos/completed`、`/todos/:id`、`/todo-types` |
| POST | `/todos` |
| PATCH | `/todos/:id` |
| GET | `/inbox`、`/inbox/advice/:id`、`/inbox/advice/:id/images/:message_id`、`/inbox/advice/:id/thread`、`/inbox/advice/:id/related` |
| POST | `/inbox/advice/:id/accept`、`/dismiss`、`/restore`、`/memo`、`/kind`、`/messages`、`/proposal/adopt`、`/proposal/discard`、`/session/reset` |
| POST | `/inbox/candidates/:id/accept`、`/dismiss`、`/restore` |
| GET | `/memories`、`/memories/tags` |

- 不註冊的包括：設定、MCP、Agent、排程、session、logs、events、記憶 API 的寫入、自我更新等。
- 唯一會寫記憶的是收件匣的 `/memo`（含 `replace_id` 取代既有記憶）。這是擁有者在 Q4 選的「記下來」，屬於刻意開放。
- 加一個測試列出第二個伺服器的全部路由，與上表逐一比對。之後若有人新增路由而沒改測試，測試就會失敗。
- 不套用 `SameOrigin`，因為 Mini App 的來源是公開網域；跨站請求偽造靠 Bearer 通行證擋，不用 cookie。

### Telegram 選單入口

- 開關打開且 `public_url` 有值時，呼叫 Bot API `setChatMenuButton`：`chat_id` 是 `admin_id`，`menu_button` 是 `{type:"web_app", text:"telebrain", web_app:{url: public_url}}`。
- 關閉或清空網址時，對同一個 chat 設回 `{type:"default"}`。
- 呼叫失敗只記日誌，不擋設定儲存。

### 設定頁

新增「手機 Mini App」區塊，內容如下：

- 開關、port、對外網址三個欄位。
- 狀態：未啟用、執行中（127.0.0.1:port）或啟動失敗原因。
- Cloudflare Tunnel 步驟，可以複製指令：
  1. `cloudflared tunnel login`
  2. `cloudflared tunnel create telebrain`
  3. `cloudflared tunnel route dns telebrain <子網域>`
  4. 設定檔 ingress 指向 `http://127.0.0.1:<port>`
  5. `cloudflared service install`
- 警示文字：「開啟後可以從網路上存取待辦與收件匣；只有你的 Telegram 帳號能登入。」

## Implementation Contract

**行為**：見 `telegram-mini-app` spec。

**介面／資料**：
- 新設定區塊 `miniapp` 的三個鍵。
- 第二個 HTTP 伺服器。
- `POST /mini/api/session`。
- `/mini/api/*` 白名單。
- `setChatMenuButton` 呼叫。

**失敗模式**：
- 驗證失敗回 401，不分原因。
- 超過頻率回 429。
- 第二個伺服器啟動失敗不影響主程式。
- 選單設定失敗只記日誌。

**驗收**：
- domain 單元測試：initData 驗證，含官方測試向量、竄改欄位、過期、未來時間、非擁有者、缺 hash；通行證簽發、雜湊比對、過期、上限、清空時機。
- 路由白名單測試。
- controller 測試：401、429、標頭。
- 設定驗證測試。
- 契約測試（`GOWORK=off`）：開關打開後 8767 能取得通行證並讀 `/mini/api/todos`；`/api/settings` 經由 8767 回 404；關閉後 port 不再監聽。
- `scripts/test-views.cjs`：設定區塊。

**範圍**：
- 在內：上述。
- 不在內：手機畫面。

## Risks / Trade-offs

- [bot token 外洩就能偽造 initData] → token 本來就是最高機密，外洩時連 Telegram 聊天都已失守；設定頁顯示「token 變更後所有通行證失效」。
- [Tunnel 網址被掃描] → 沒有有效 initData 就拿不到通行證，白名單外的路徑一律 404，session 端點有頻率限制。
- [處理函式本身的漏洞透過公開網址被利用] → 白名單只開手機需要的；設定與 token 相關的路由完全不存在於第二個伺服器。
- [通行證在手機 webview 被竊] → 只放在記憶體變數，不寫 localStorage；有效期 1 小時。

## Migration Plan

- 新增設定鍵，預設關閉，既有使用者行為不變。回滾：程式回退後鍵無作用。
