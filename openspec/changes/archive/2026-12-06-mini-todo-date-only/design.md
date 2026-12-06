## Context

- 手機 `views/mini/todos.js` 編輯面板有「到期日」與「時間」兩欄（約 262–287 行），並有「要先選到期日」驗證。
- 桌面 `views/js/planning/todos.js` `editorDirtyPatch`：只有 `todo-editor-due-date`，`due !== 初始值` 才送 `due_at`。

## Decisions

- 移除時間欄位與相關驗證（「要先選到期日」只為時間存在，一併移除）。
- 編輯既有待辦：日期與開啟時相同就不送 `due_at`；改了才送日期字串，清空送 `null`。
- 新增待辦：有選日期才送 `due_at`（日期）。

## Implementation Contract

- **行為**：見 spec delta。
- **驗收**：`scripts/test-mini.cjs` 涵蓋「Edit sheet has no due time field」，以及改日期時送出新日期；既有待辦情境照舊通過。
- **範圍**：只有手機前端。
