## Why

「資料」工具目前依資料類型分成記憶、專案、對話紀錄三個分頁，要找「某個聊天記了什麼、談過什麼」得在三處切換。`docs/design/console.md` 第 3 節定案改為依情境分類的「情境」頁：先選全域、某個專案或某個聊天，再看那個情境的設定、記憶與對話紀錄。

## What Changes

- 導覽「資料」改名「情境」，URL 仍用 `view=data`。
- 左欄依序：總覽（所有記憶、所有對話紀錄）、全域、專案（附「＋ 新增」）、聊天；可搜尋專案或聊天名稱，專案標示「可寫」「停用」。
- **專案**：右欄顯示專案設定（啟用切換、可寫切換、路徑、別名、說明、系統提示以先讀後改編輯，都立即生效）與相關對話紀錄；可刪除專案。專案沒有自己的記憶，不顯示記憶區塊。
- **可寫**：開啟前用確認框寫明 agent 能在哪個資料夾做什麼；關閉不需確認。
- **全域**：顯示全域記憶。**聊天**：顯示該聊天的記憶與對話紀錄。
- **新增記憶**：範圍即目前情境（全域或該聊天）。
- **總覽**：所有記憶標示所屬情境並可跳轉；所有對話紀錄以表格呈現。
- 刪除專案、刪除記憶改用共用確認框，取代原生 `confirm`。
- 純前端，不改 API。

## Non-Goals (optional)

範圍排除記錄在 `design.md`。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `control-console-shell`：「資料」工具改為依情境分類的「情境」頁，導覽標籤與 URL 分區值隨之改變。

## Impact

- 前端：`src/static/index.html`、`src/static/css/pages.css`、`src/static/js/data/`、`src/static/js/shell/url.js`、`src/static/js/shell/nav.js`
- 測試：`src/settings/tests.rs`、`scripts/test-control-panel.cjs`
- 文件：`docs/design/frontend.md`、`docs/design/implementation-gap.md`
- API 與資料庫不變
