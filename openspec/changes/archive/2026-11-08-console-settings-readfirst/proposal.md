## Why

設定頁目前是整頁「標籤＋輸入框」表單，看不出哪些值已設定、改了什麼，也容易誤改。`docs/design/console.md` 第 2 節定案「先讀後改」：先顯示名稱與目前值，按「修改」才在原處展開輸入。秘密欄位也應鎖定並顯示末四碼，讓操作者確認目前使用的是哪一組 token。

## What Changes

- **左欄分組清單**：分組標題（Telegram、大腦與 Agent、系統）、每組一行目前值摘要、「未儲存／待套用」標記、搜尋設定。
- **右欄先讀後改**：聊天、收件匣規則、大腦、系統分組的單值欄位改為「名稱＋目前值＋修改」，按「修改」就地展開，可「取消」或「確定」。
- **秘密欄位**：Bot token、user-client `api_hash`、待辦目的地 token 鎖定顯示 `••••末四碼 · 已鎖定`，按「更換」才出現 password 輸入框。
- **儲存列**：有未儲存編輯時，右欄底部顯示「N 項未儲存 · 捨棄 · 儲存」，一次存全部分組。
- **待套用提示**：左欄底部列出待套用的分組並提供「套用並重啟…」，確認框取代瀏覽器原生 `confirm`。
- **後端**：`GET /settings/api/config` 新增 `secret_hints`，回傳上述三個秘密欄位的末四碼。
- 移除設定頁頂端的頁面操作列。

## Non-Goals (optional)

範圍排除與後續變更記錄在 `design.md`。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`：設定頁分組清單、先讀後改、秘密欄位提示、儲存列與待套用提示；`GET /settings/api/config` 回傳 `secret_hints`；儲存與套用的位置改變。

## Impact

- 前端：`src/static/index.html`、`src/static/css/pages.css`、`src/static/js/settings/`、`src/static/js/shell/nav.js`
- 後端：`src/config.rs`、`src/settings/handlers.rs`
- 測試：`src/config.rs`、`src/settings/tests.rs`、`scripts/test-control-panel.cjs`
- 文件：`docs/design/frontend.md`、`docs/design/implementation-gap.md`
- API：`GET /settings/api/config` 新增 `secret_hints` 欄位，既有欄位不變
