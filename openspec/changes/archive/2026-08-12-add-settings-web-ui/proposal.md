## Why

telebrain 要發佈給一般使用者，但設定只能手寫 `config.yaml`：YAML 門檻高，MCP server port 被佔用這類錯誤使用者也不會自己排查。需要一個內建的設定介面，讓使用者用瀏覽器完成設定、即時驗證（如 port 可用性），並在設定就緒後真正啟動完整服務。

## What Changes

- 新增內建設定頁：由 telebrain 自己的 HTTP server serve，瀏覽器開啟即可編輯設定（Telegram token、MCP host/port、agent、chat allowlist 等）
- 新增兩段式啟動：設定缺失或無效（含 port 被佔用）時只啟動「設定模式」listener（OS 指派 ephemeral port），完整 runtime 暫不啟動；設定儲存並通過驗證後才啟動完整 runtime
- 設定儲存時即時驗證：port 可用性、必填欄位、數值範圍；驗證失敗在頁面上呈現
- 「套用並重啟」：設定寫回 `config.yaml` 後在同一 process 內重建完整 runtime，不需使用者手動重開程式
- 設定頁 listener 只綁定 127.0.0.1，不對外開放
- 若 tray change 已落地：tray 選單新增「開啟設定」項，開啟瀏覽器指向設定頁

## Non-Goals

- 不做獨立桌面 app（Tauri/Electron）；設定頁由內建 server serve
- 不引進前端 build 管線（npm/bundler）；頁面為內嵌單檔 HTML
- 不多使用者、不做登入權限；本機單人工具，localhost 綁定即為界線
- 不取代 YAML 手改；進階使用者仍可直接編輯 `config.yaml`
- 本 change 不修改 tray change 的既有行為（設定檔缺失時跳對話框）；兩者整合在各自落地後另行調整

## Capabilities

### New Capabilities

- `settings-web-ui`: 內建瀏覽器設定介面，涵蓋設定讀寫與驗證、兩段式啟動（設定模式）、套用並重啟 runtime、localhost-only 綁定

### Modified Capabilities

（無）

## Impact

- Affected specs: 新增 `settings-web-ui`
- Affected code:
  - New: `src/settings/mod.rs`（設定模式 listener、API handlers、內嵌設定頁 assets）
  - Modified: `src/main.rs`（兩段式啟動分流、套用後 runtime 重建）、`src/config.rs`（設定寫回與驗證）、`src/mcp/server.rs`（設定頁路由掛載）
  - Removed: （無）
