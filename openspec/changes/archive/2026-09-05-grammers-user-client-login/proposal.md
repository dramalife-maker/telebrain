## Why

設定頁 user-client 登入目前掛 `UnimplementedLoginBackend`，運算子一按「開始登入」就得到 stub 錯誤；inbox 秘書需要真實 MTProto session 才能啟用擷取與 digest。

## What Changes

- 以 Rust `grammers` 實作 `GrammersLoginBackend`，完成 api_id／api_hash／手機驗證碼／可選 2FA 流程
- 正式預設 `default_login_backend_factory` 改為 grammers（測試仍可注入 `MockLoginBackend`）
- Session 以 grammers 可重開的本機儲存落地（與 bot token 分離）；設定 API 仍不回傳 raw session
- 登入錯誤（無效驗證碼、需註冊、網路／API 失敗）回傳可讀訊息給設定頁

## Non-Goals

（詳見 design.md Goals／Non-Goals）

## Capabilities

### New Capabilities

- `grammers-login`: 正式環境以 grammers 完成 Telegram user-client 登入並持久化可重開 session

### Modified Capabilities

- `telegram-user-client`: 補上「正式登入後端為 grammers／session 格式與設定頁成功路徑」的規範，與既有「可選／設定頁可登入」對齊實作

## Impact

- Affected specs: `grammers-login`（new）、`telegram-user-client`（modified）
- Affected code:
  - Modified: `Cargo.toml`、`src/telegram_user/auth.rs`、`src/telegram_user/mod.rs`、`src/settings/state.rs`、`src/settings/handlers.rs`（若 session 路徑／生命週期需配合）、`src/inbox/gate.rs`（若 session 檔名／判定「有效 session」需對齊 SqliteSession）
  - New: `src/telegram_user/grammers_login.rs`（或同等模組）
  - Removed: 無（可保留 `UnimplementedLoginBackend` 僅供文件／緊急 fallback，或刪除改由 grammers 為唯一正式後端）
