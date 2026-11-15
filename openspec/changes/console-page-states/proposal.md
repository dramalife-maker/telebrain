## Why

`docs/design/console.md` §6 列為尚未設計：載入中、讀取失敗與重試、服務無法連線的全頁狀態。目前各工具讀取失敗只顯示「無法載入，請確認服務仍在運行，再切換頁面重試。」，沒有重試按鈕；服務停掉時只有頂部狀態變成「無法連線」，頁面仍顯示舊資料而沒有說明，恢復後也不會自動重新載入。

## What Changes

- 載入中：每個工具第一次載入資料時，超過 300ms 尚未完成就在該工具面板顯示原生 `<progress>`（無 value）＋`載入中…`，資料到達後換成內容；少於 300ms 不顯示，避免閃爍。
- 讀取失敗：取代現有的提示文字，改為紅底區塊 `無法載入<工具名稱>：<原因>` 與 `重試` 按鈕；按下重新執行該工具的載入；已有的舊內容保留不清空。
- 服務無法連線：`GET /api/status` 連續 2 次失敗時，在頂部導覽下方顯示全寬橫幅 `無法連線到 telebrain，正在自動重試…`、上次連線成功時間與 `立即重試`；恢復連線時橫幅消失、宣告 `已重新連線`，並重新載入目前工具。
- 適用：總覽、行事曆、收件匣、排程、情境、設定。

## Non-Goals (optional)

- 離線時暫存操作、自動重送寫入請求。
- Service Worker 或離線快取。
- 設定模式（首次設定）頁面的狀態。
- 後端修改。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `control-console-shell`: 新增工具載入中、讀取失敗重試與服務無法連線的狀態。

## Impact

- Affected specs: `control-console-shell`
- Affected code:
  - New: src/static/js/shell/page-state.js（載入中延遲顯示、失敗區塊、連線橫幅）
  - Modified: src/static/js/shell/status.js（`toolLoadFailure` 改用新區塊、連續失敗計數與恢復）、src/static/js/shell/nav.js（工具載入包裝）
  - Modified: src/static/index.html（橫幅與各工具狀態容器）、src/static/css/pages.css、src/static/css/shell.css
  - Modified: scripts/test-control-panel.cjs
  - Modified: docs/design/console.md（移除 §6 對應待辦並描述規則）、docs/design/frontend.md
- 前置：須在 `console-mobile-drilldown` 封存後實作（共用 shell 與各工具選取檔案）。
