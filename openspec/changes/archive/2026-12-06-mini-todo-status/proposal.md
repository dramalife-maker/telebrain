## Why

擁有者 2026-12-06 實測手機 Mini App：待辦只有「未完成／已完成」，進行中的待辦看不出來也設不了。擁有者確認原型 `dist/proto/mini-todo-status.html`，並選擇狀態按鈕點了立即生效（A）。

## What Changes

- 待辦清單：
  - 進行中（`doing`）的待辦排在各組最前面。
  - 圓圈改成半滿的青色，標題旁加「進行中」標籤。
  - 點圓圈仍是一鍵完成。
- 編輯面板最上面加狀態按鈕：未開始／進行中／已完成。
  - 點了立即 `PATCH /mini/api/todos/:id` 改狀態，不用按儲存。
  - 失敗時還原並顯示錯誤。
  - 新增待辦時不顯示這排按鈕。
- 只改手機前端，後端不改（`PATCH` 已接受 `status`）。

## Non-Goals

- 桌面版。
- 清單顯示已取消的待辦。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `mini-app-ui`：「Mini App todos tab」加入進行中顯示與狀態按鈕。

## Impact

- Affected specs: mini-app-ui
- Affected code: views/mini/todos.js, views/mini/sheet.js（若需要）, views/mini/mini.css, scripts/test-mini.cjs, CHANGELOG.md
