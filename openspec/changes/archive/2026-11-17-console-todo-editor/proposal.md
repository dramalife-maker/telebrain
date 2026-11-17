## Why

`todo-fields` 讓待辦有了標題、內文、類型、開始時間與來源，但控制台只能新增一句話和切換狀態，看不到也改不了這些欄位。這是待辦擴充的第三份，接在 `todo-fields` 之後。

## What Changes

- 總覽與行事曆的待辦列顯示標題（舊待辦以內文代替）、類型標籤，以及有開始時間時的 `M/D 開始` 標籤。
- 點待辦標題開啟編輯對話框：可改標題、內文、類型、開始日期與時間、期限日期與時間；顯示唯讀的來源與完成時間。儲存只送出有改動的欄位。
- 快速新增卡片：第一行當標題，其餘行當內文；當天的行內輸入框當標題。

## Non-Goals

- 開始時間不改變待辦的顯示位置、分組或排序，也不在行事曆上畫出期間。
- 不在編輯對話框管理類型清單（在設定頁管理）。
- 不提供刪除待辦（沿用取消）。
- 不點擊來源跳轉到原始訊息。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `daily-planning`：待辦列顯示新欄位、新增編輯對話框、快速新增拆分標題與內文。

## Impact

- 前端：src/static/index.html、src/static/js/planning/（todos.js、overview.js、calendar.js 等）、src/static/css/pages.css、scripts/test-control-panel.cjs。
- 不改後端。