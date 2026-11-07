## Why

總覽和行事曆目前都以大月曆為主，差異不大，也不符合 `docs/design/console.md` 定案的版型：總覽應該是一張每日桌面，行事曆才負責看整個月。待辦也只有未完成、完成、取消，看不出哪些已經開始做。

## What Changes

- **總覽**：上方本週七天，下方依狀態分欄（逾期、選定日、未排日期），右側是 agent 進行中；移除狀態區塊，設定模式的原因改在頁首提示。
- **行事曆**：待辦改成色條，排程以 `◷ 時間 標題` 呈現，點日期看明細，右側列出沒有日期的待辦。
- **待辦狀態**：新增 `doing`（進行中），`open` 與 `doing` 都算未完成。行事曆的狀態按鈕依 ○、◐、✓ 循環；總覽的勾選框負責完成，進行中在標題前顯示 ◐。
- **快速新增**：右下角按鈕開啟小卡片，取代頁面操作列的「新增待辦」和原本的新增表單。
- **復原**：完成、取消、快速新增後，底部提示提供「復原」，約 6 秒消失；取代列上的 Undo。
- **取消**：每列保留「取消」按鈕。
- **API**：`/api/todos` 回傳 `open` 與 `doing`，`PATCH /api/todos/{id}` 接受 `doing`，`/api/calendar` 的待辦帶 `status` 並包含已完成。
- **大腦**：`mytodo_list` 預設列出 `open` 與 `doing`，新增 `mytodo_start`。
- **資料庫**：重建 `todos` 資料表以放寬 `status` 的 CHECK 條件。

## Non-Goals (optional)

範圍排除與後續變更記錄在 `design.md`。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `daily-planning`：待辦 API、總覽清單、新增待辦與月曆的需求改寫，新增週列、待辦狀態、復原與快速新增。
- `control-console-shell`：總覽不再顯示運行狀態區塊，只在設定模式顯示原因。
- `desktop-app-shell`：`GET /api/status` 的欄位不變，版本與已運行時間的顯示位置改為全站標籤。
- `kiro-acp-brain`：個人待辦 MCP 工具新增 `mytodo_start`。

## Impact

- 前端：`src/static/index.html`、`src/static/css/pages.css`、`src/static/js/planning/`、`src/static/js/shell/status.js`
- 後端：`src/db/schema.sql`、`src/db/store.rs`、`src/db/userdata.rs`、`src/settings/handlers.rs`、`src/mcp/tools.rs`
- 測試：`src/settings/tests.rs`、`src/db/store.rs`、`src/db/userdata.rs`、`src/mcp/tools.rs`、`scripts/test-control-panel.cjs`
- 文件：`docs/design/frontend.md`、`docs/design/implementation-gap.md`
- 資料：`todos` 資料表重建，既有資料全部保留
- API：`GET /api/todos` 與 `GET /api/calendar` 新增回傳內容；差距表的 `todo-doing-status` 併入本變更
