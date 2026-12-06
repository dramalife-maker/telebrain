## Why

擁有者在外時想用手機看行事曆、處理待辦與收件匣卡片。控制台只聽 127.0.0.1，安全主要靠「外面連不到」；Telegram Mini App 需要公開的 HTTPS 網址。擁有者 2026-12-06 以 grill-me 決定（Q1–Q5）：

- 用 Cloudflare Tunnel 接進來，telebrain 另開只聽本機的獨立 port，上面只有 Mini App 的頁面與 API。
- 以 Telegram `initData` 簽章驗證身分，換一張 1 小時的記憶體通行證。
- 功能限行事曆、待辦、收件匣。
- 總開關預設關閉。

本變更是後端閘道；手機畫面另開 `mini-app-ui`，依賴本變更。原型在 `dist/proto/miniapp.html`。

## What Changes

- **新增設定**（擁有者 2026-12-06 同意新增 app_settings 鍵）：
  - `miniapp.enabled`：預設 false。
  - `miniapp.port`：預設 8767。
  - `miniapp.public_url`：Tunnel 的 HTTPS 網址。
- **獨立監聽**：開關打開且設定有效時，在 `127.0.0.1:<port>` 啟動第二個 HTTP 伺服器，只提供兩樣東西：
  - Mini App 的靜態檔（`views/mini/` 與 `views/js/shared/`）。
  - `/mini/api/*`。
- **驗證**：
  - `POST /mini/api/session`：驗證 `initData`。條件是 HMAC 正確、`auth_date` 在 10 分鐘內、`user.id` 等於 `chat.admin_id`。通過後簽發 1 小時通行證，通行證只存在記憶體。
  - 其他 `/mini/api/*` 都要帶 `Authorization: Bearer <通行證>`。
  - 限制請求頻率，每次存取都寫進日誌。
- **白名單 API**：只轉接下列既有的控制台處理函式，其他一律 404。
  - 行事曆讀取。
  - 待辦：列表、單筆、新增、修改；待辦類型讀取。
  - 收件匣：列表、詳情、圖片、相關、記下來、類型、加入待辦／略過／復原、討論訊息與提議、重設討論。
  - 記憶：唯讀列表與標籤，供「相關」展開與標籤建議。
- **Telegram 入口**：開關打開且有 `public_url` 時，把 bot 對擁有者私訊的選單按鈕設成開啟 Mini App；關閉時改回預設。
- **設定頁**：新增「手機 Mini App」區塊，內容是開關、port、對外網址，以及 Cloudflare Tunnel 的設定步驟。

## Non-Goals

- 手機畫面本身（`mini-app-ui`）。
- 代裝或代管 cloudflared。
- 設定、Agent、排程、記憶寫入、情境頁的手機版。
- 即時推播（手機版用輪詢與操作後重抓）。

## Capabilities

### New Capabilities

- `telegram-mini-app`: Mini App 的獨立監聽、身分驗證、通行證、白名單 API、Telegram 選單入口、設定。

### Modified Capabilities

(none)

## Impact

- Affected specs: telegram-mini-app (new)
- Affected code:
  - 新增：`domain/miniapp`、`controllers/miniapp`、`routers/miniapp.go`
  - 修改：`domain/settings`（新區塊）、`cmd/server`（第二個伺服器的生命週期）、`services/telegram`（setChatMenuButton）、`views/js/settings`（新區塊）
  - 測試與文件：`scripts/test-views.cjs`、`contract-tests`、`AGENTS.md`、`CHANGELOG.md`
