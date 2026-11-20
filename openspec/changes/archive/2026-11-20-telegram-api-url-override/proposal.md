## Why

使用者計畫把 telebrain 改寫成 Go，改寫前要先建立從外部介面驅動執行檔的黑箱契約測試（`contract-tests-foundation`）。Telegram Bot API 的網址目前寫死為官方網址（`TelegramAdapter::new` 以 `Bot::with_client` 建立，沒有覆寫點），測試無法把 Bot 流量導向假的 Bot API。

## What Changes

- 啟動時讀取環境變數 `TELEBRAIN_TELEGRAM_API_URL`；有設定時，Telegram adapter 的所有 Bot API 呼叫（含 `getMe`、檔案下載、callback 回覆、編輯訊息）改用此網址為基底。
- 值必須是 http 或 https 網址，否則啟動失敗並在錯誤訊息中指出此環境變數。
- 使用覆寫時於啟動日誌記一筆警告（含網址主機，不含 token）。
- 不在設定頁或任何 API 顯示、不存入資料庫。

## Non-Goals

- 覆寫 MTProto（個人帳號）連線。
- 其他外部服務的覆寫（agent CLI 與外部 MCP 已可經設定替換）。
- 時鐘注入。

## Capabilities

### New Capabilities

- `contract-test-hooks`：供黑箱測試使用的執行期替換點。

### Modified Capabilities

（無）

## Impact

- Affected specs: contract-test-hooks（新）
- Affected code:
  - Modified: src/chat/telegram.rs, src/main.rs
  - New: none
  - Removed: none
- 未設定環境變數時行為完全不變。
