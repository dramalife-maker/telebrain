## Why

登入時填的 `api_id`／`api_hash` 只用一次就丟；重啟後長駐收訊無法組 `SenderPool`，運算子也得重填憑證才能再登。

## What Changes

- 登入成功（或首次成功請求驗證碼並完成授權）後，將 `api_id` 與 `api_hash` 持久化到 SQLite 設定（與 bot token 分開）
- 設定 GET／頁面載入時回填 `api_id`；`api_hash` 以既有 `SECRET_MASK` 遮罩，PUT／再登入可保留原值
- status／user-client API 仍不回傳 raw `api_hash`／session
- 重啟後已存憑證可供 reopen client／重登預填，不必每次重打

## Non-Goals

（見 design.md）

## Capabilities

### New Capabilities

- `user-client-api-creds`: 持久化並遮罩 user-client 的 api_id／api_hash，供重啟重開與再登入

### Modified Capabilities

- `telegram-user-client`: 登入成功路徑必須留下可重開所需的 API 憑證（至少 api_id，連同遮罩的 api_hash）
- `settings-sqlite-store`: app_settings（或同等）新增／往返 user-client API 憑證欄位
- `settings-web-ui`: 設定頁載入預填 api_id、api_hash 遮罩保留

## Impact

- Affected specs: `user-client-api-creds`（new）、`telegram-user-client`、`settings-sqlite-store`、`settings-web-ui`
- Affected code:
  - Modified: `src/config.rs`、`src/db/schema.sql`、`src/db/settings.rs`、`src/db/store.rs`、`src/settings/handlers.rs`、`src/settings/page.html`、`src/settings/tests.rs`
  - Possibly: `src/telegram_user/`（登入成功寫入憑證）、`src/main.rs`（若 reopen 讀設定）
