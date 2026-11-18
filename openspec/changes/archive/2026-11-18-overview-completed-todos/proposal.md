## Why

總覽只顯示未開始與進行中的待辦，打勾完成後項目就消失，運營者點某一天時看不到自己那天完成了什麼、完成了多少。

## What Changes

- 新增 `GET /api/todos/completed?from=&to=`：回傳 `completed_at` 落在指定本地日期範圍（依 `scheduler.timezone`）的已完成待辦。
- 總覽的當天清單下方新增預設收合的「已完成 N」群組，列出那天完成的待辦（刪除線標題與完成時間）；取消勾選即改回未開始。
- 在總覽打勾完成的待辦移到這個群組，不再直接消失。
- 週條每天顯示當天完成數 `✓ N`。
- 已取消的待辦不顯示。

## Non-Goals

- 不改行事曆頁。
- 不做跨週或月份的完成統計。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `daily-planning`：新增已完成待辦 API，總覽顯示當天已完成與週條完成數。

## Impact

- 後端：src/db/userdata.rs、src/settings/handlers.rs、src/settings/tests.rs。
- 前端：src/static/index.html、src/static/js/planning/overview.js（必要時 todos.js）、src/static/css/pages.css、scripts/test-control-panel.cjs。