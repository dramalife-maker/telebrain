## Why

使用者希望 telebrain 能用可設定的稱呼對自己說話；目前啟動 hello 與大腦 briefing 都沒有這個欄位。

## What Changes

- `app_settings` 新增可選「對使用者的稱呼」字串（空／NULL = 不帶稱呼）
- Settings 大腦分類可編輯該欄；往返 SQLite
- 啟動 hello：有稱呼時帶入，空則維持不帶稱呼的現有句式
- 大腦 briefing：支援 `{{operator}}` 佔位替換；空值替換成空字串且不另外附加稱呼句

## Capabilities

### New Capabilities

- `operator-salutation`: 使用者稱呼的儲存、Settings 編輯、hello／briefing 注入

### Modified Capabilities

- `brain-briefing-settings`: briefing 組裝含 `{{operator}}`
- `settings-web-ui`: 大腦分類新增稱呼欄與 briefing 說明
- `settings-sqlite-store`: schema／讀寫新欄位
- `configurable-home-thread`: hello 內容可含稱呼（目的地規則不變）

## Impact

- Affected specs: `operator-salutation`（new）、`brain-briefing-settings`、`settings-web-ui`、`settings-sqlite-store`、`configurable-home-thread`
- Affected code:
  - Modified: `src/db/store.rs`、`src/db/schema.sql`、`src/db/settings.rs`、`src/config.rs`、`src/brain.rs`、`src/main.rs`（`hello`）、`src/settings/page.html`、`src/settings/handlers.rs`、`src/settings/tests.rs`
