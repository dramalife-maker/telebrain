## Why

Inbox 白名單目前只有 chat id；運算子回頭看設定時無法對應到哪個聊天室，尤其群組 id 不易辨識。

## What Changes

- `inbox_whitelist` 新增可選顯示名稱（`label`）
- Config／API 的 DM／群組白名單改為「id + 可選名稱」條目；執行期收訊仍只依 id
- 設定頁改為可編輯 id／名稱列；從最近對話挑選時帶入對話 title 為名稱
- 既有只有 id 的列遷移後 `label` 為空

## Capabilities

### New Capabilities

- `inbox-whitelist-labels`: inbox 白名單條目可選顯示名稱的儲存與編輯

### Modified Capabilities

- `settings-sqlite-store`: `inbox_whitelist` schema／往返含 label
- `settings-web-ui`: 白名單 UI 顯示／編輯名稱；recent-dialog 帶入 title
- `inbox-capture`: 白名單條目形狀含可選名稱（收訊門檻仍只看 id）

## Impact

- Affected specs: `inbox-whitelist-labels`（new）、`settings-sqlite-store`、`settings-web-ui`、`inbox-capture`
- Affected code:
  - Modified: `src/db/schema.sql`、`src/db/store.rs`、`src/db/settings.rs`、`src/config.rs`、`src/inbox/whitelist.rs`、`src/settings/page.html`、`src/settings/handlers.rs`（若需）、`src/settings/tests.rs`、相關 inbox／receive 測試組裝
