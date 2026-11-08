## Why

首次設定要使用者自己查出管理員 ID 和家用群組 ID，對新使用者是最大的卡關點，而開源後這是每個人的第一步。`docs/design/console.md` 第 3 節定案改成兩步驟：貼上 Bot token，傳訊息給 bot 後按「偵測」自動找出 ID。

## What Changes

- **首次設定畫面**：兩個步驟卡片。步驟 1 貼上 Bot token 並即時檢查格式；步驟 2 用自己的帳號傳訊息給 bot（或在群組裡傳）後按「偵測」，從偵測到的對話中選主場，自動填入管理員 ID 與群組 ID；也可改為手動填寫。唯一主要動作「儲存並啟動」。
- **家用群組可留空**：選私訊或留空時，主場就是你和 bot 的私訊。
- **完成畫面**：啟動後顯示「到 Telegram 跟它打個招呼」，並提供前往總覽與繼續調整設定的連結。
- **後端**：新增 `POST /settings/api/setup/detect`，只在設定模式可用，以 token 呼叫 Telegram `getMe` 與 `getUpdates`（不帶 offset，不會把訊息標成已讀），回傳去重後的對話清單。
- 既有設定（`source` 為 `store`）的設定頁不變。

## Non-Goals (optional)

範圍排除記錄在 `design.md`。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`：首次設定表單改為兩步驟並可偵測對話；新增設定模式專用的偵測接口。

## Impact

- 後端：`src/settings/handlers.rs`、`src/settings/mod.rs`（或新檔 `src/settings/setup_detect.rs`）
- 前端：`src/static/index.html`、`src/static/css/pages.css`、`src/static/js/settings/`
- 測試：`src/settings/tests.rs`、`scripts/test-control-panel.cjs`
- 文件：`docs/design/frontend.md`、`docs/design/implementation-gap.md`
- 外部：設定模式下會以使用者輸入的 token 呼叫 Telegram Bot API
