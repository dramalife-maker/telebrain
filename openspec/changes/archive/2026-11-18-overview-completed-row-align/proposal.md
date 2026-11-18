## Why

總覽「已完成」群組的待辦列（`#overview-completed-list .todo-row`，由 `renderOverviewCompletedRow` 產生）勾選框與標題文字沒有垂直對齊，與上方一般待辦列不一致。

## What Changes

- 已完成列的勾選框與標題、完成時間在同一列上垂直置中對齊，間距與上方一般待辦列（`renderOverviewTodoRow` 或同類函式產生的列）一致。
- 優先重用一般待辦列的結構與 class；不改行為、文字與既有測試期望。

## Non-Goals

- 不改其他頁面或一般待辦列的樣式。

## Impact

- Affected specs: none
- Affected code: src/static/js/planning/overview.js、src/static/css/pages.css、scripts/test-control-panel.cjs