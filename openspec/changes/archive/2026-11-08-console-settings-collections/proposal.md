## Why

`console-settings-readfirst` 已把設定頁的單值欄位改成先讀後改，但允許的聊天、收件匣白名單、Agent、模型、個人帳號登入仍是舊的整片表單，風格不一致，清單變長時也難找、容易誤改。`docs/design/console.md` 第 1 節要求會增長的集合放在固定高度、可內捲且可搜尋的框裡，危險操作要有寫出項目名稱的確認框。

## What Changes

- **允許的聊天**：聊天分組內改為清單，每列顯示名稱、Chat ID、使用者數與話題摘要，點開才編輯；刪除用確認框並寫出聊天名稱。
- **收件匣白名單**：獨立為「收件匣白名單」分組（位於收件匣規則之下），左邊是私訊／群組分頁的白名單，右邊是「從最近對話挑選」；收件匣規則提供「管理白名單 →」入口。
- **Agent**：可搜尋、可展開的清單，每列顯示名稱、profile 與模型、擅長、啟用狀態；展開後可編輯、停用或啟用、刪除。新增 agent 開啟空白編輯區。
- **模型**：改為 profile 分頁，每頁可搜尋、切換「顯示全部」、刷新目錄；勾選即時生效並短暫顯示「已生效」。
- **個人帳號**：收件匣規則中以先讀後改列顯示連線狀態，按「登入」或「重新登入」才展開既有的登入步驟。
- **共用確認框**：刪除類操作改用與套用相同樣式的確認框，取代瀏覽器原生 `confirm`。
- 純前端，不改 API。

## Non-Goals (optional)

範圍排除記錄在 `design.md`。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `settings-web-ui`：新增收件匣白名單分組、允許的聊天清單、Agent 清單、個人帳號列與刪除確認框；模型目錄改為 profile 分頁；設定分組增為八個。

## Impact

- 前端：`src/static/index.html`、`src/static/css/pages.css`、`src/static/js/settings/`
- 測試：`src/settings/tests.rs`、`scripts/test-control-panel.cjs`
- 文件：`docs/design/frontend.md`、`docs/design/implementation-gap.md`
- API 與資料庫不變
