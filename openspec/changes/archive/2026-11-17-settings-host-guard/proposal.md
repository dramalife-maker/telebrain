## Why

設定 API 的同源檢查只比對 `Origin` 與 `Host` 是否相同，沒有限制 `Host` 必須是本機名稱。惡意網頁可用 DNS rebinding 讓自己的網域解析到 127.0.0.1，此時 `Origin` 與 `Host` 一致而通過檢查，進而呼叫設定 API。新的外部同步連接器還會把已存 token 沿用到修改後的網址，讓這條路徑可以把 token 送到攻擊者的伺服器。

## What Changes

- 設定 API（含控制台使用的 `/api/*` 與 `/settings/api/*`）只接受 `Host` 為 `127.0.0.1`、`localhost` 或 `[::1]`（可帶 port）的請求，其他一律 HTTP 403。
- 連接器 PATCH 改了 `url` 卻沒有一起送 `token` 時，清除已存的 token。

## Non-Goals

- 不改 MCP 端點的 bearer 驗證。
- 不新增登入或 CSRF token 機制。
- 不改 listener 綁定位址（維持 127.0.0.1）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`：設定 API 拒絕非本機 Host。
- `todo-sync-connectors`：改網址未附 token 時清除 token。

## Impact

- 後端：src/settings/handlers.rs、src/todo_sync/http.rs、src/settings/tests.rs。
- 桌面視窗與瀏覽器皆以 127.0.0.1 存取，行為不變。