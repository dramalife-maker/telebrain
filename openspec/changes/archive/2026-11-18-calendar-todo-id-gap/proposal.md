## Why

行事曆選定日明細的待辦列，標題與 id 之間沒有間距，顯示成「買牛奶#1」；總覽同一種列顯示為「買牛奶 #1」。

## What Changes

- 行事曆選定日明細與未排日期清單的待辦列，標題與 id、類型與開始標籤之間的間距與總覽一致。
- 不改行為、文字與既有測試期望。

## Non-Goals

- 不改月曆格內的待辦條。

## Impact

- Affected specs: none
- Affected code: src/static/css/pages.css（必要時 src/static/js/planning/todos.js）、scripts/test-control-panel.cjs