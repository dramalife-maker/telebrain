## Why

總覽與行事曆的一般待辦列（`.todo-row`）勾選框在上方、標題與 id 往下掉約 12px，沒有垂直對齊；總覽「已完成」列已修正為置中對齊（945a523），一般列需一致。

## What Changes

- 總覽（今天、逾期、未排日期清單）與行事曆（選定日明細、未排日期）的一般待辦列，勾選框或狀態按鈕與標題、id、類型與開始標籤垂直置中對齊，與「已完成」列一致。
- 標題換行成多行時，勾選框對齊第一行文字，不置中到整列。
- 不改行為、文字與既有測試期望。

## Non-Goals

- 不改月曆格內的待辦條。
- 不改右鍵選單與編輯對話框。

## Impact

- Affected specs: none
- Affected code: src/static/css/pages.css（必要時 src/static/js/planning/todos.js）、scripts/test-control-panel.cjs