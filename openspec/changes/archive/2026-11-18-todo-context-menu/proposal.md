## Why

在行事曆與總覽操作待辦時，改狀態、改類型、取消都要分別找控制項或開編輯對話框。運營者希望在待辦上按右鍵就能快速操作。

## What Changes

- 行事曆（月曆格、選定日明細、未排日期）與總覽的待辦列支援右鍵選單：編輯、未開始／進行中／完成（目前狀態打勾）、設定類型（子選單列出類型與「無類型」）、取消待辦。
- 鍵盤可用選單鍵或 Shift+F10 開啟；觸控裝置長按開啟。
- 操作沿用既有 API 與既有的復原提示；改為進行中會由後端自動填開始時間（`todo-auto-start`）。

## Non-Goals

- 不改排程項目的互動。
- 不新增刪除待辦。
- 不改編輯對話框本身。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `daily-planning`：待辦列新增右鍵選單。

## Impact

- 前端：src/static/index.html、src/static/js/planning/（todos.js、calendar.js、overview.js，或新增共用選單檔）、src/static/css/pages.css、scripts/test-control-panel.cjs、docs/design/frontend.md（若新增 JS 檔）。