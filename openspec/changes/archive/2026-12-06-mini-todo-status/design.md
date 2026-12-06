## Context

- 待辦狀態：`open`（未開始）、`doing`（進行中）、`done`、`cancelled`。
- 手機待辦在 `views/mini/todos.js`：
  - 圓圈呼叫 `miniTodoSetStatus(id, done/open)`。
  - 編輯面板已有「取消這個待辦」（PATCH `cancelled`）。
- 原型：`dist/proto/mini-todo-status.html`。

## Decisions

### 清單

- 每組內排序：`doing` 在前，其餘維持現行順序。
- `doing` 的列：
  - 圓圈是半滿青色（新增 CSS 變數，例如 `--mini-doing`，深淺兩套）。
  - 標題右邊加「進行中」小標籤（在到期標籤之前）。
- 點圓圈：`open` 或 `doing` 都改為 `done`；`done` 改回 `open`（維持現行）。

### 編輯面板狀態按鈕

- 只在編輯既有待辦、且狀態不是 `cancelled` 時顯示：三段式按鈕「未開始／進行中／已完成」，目前狀態為選取樣式。
- 點擊未選取的段：
  1. 立即把選取樣式移到該段。
  2. 呼叫 `PATCH /mini/api/todos/:id` `{status}`。
  3. 成功：更新 todo store，清單重畫；設為已完成時觸發 success haptic。面板不關閉。
  4. 失敗：選取樣式還原到原本的段，面板內顯示錯誤。
- 請求進行中時三段都停用，避免連點。
- 標題、到期等欄位仍要按「儲存」才送出，與狀態按鈕互不影響。

## Implementation Contract

- **行為**：見 `mini-app-ui`「Mini App todos tab」的修改。
- **驗收**：`scripts/test-mini.cjs` 涵蓋：
  - 進行中標籤與排序
  - 面板切換狀態立即 PATCH
  - 失敗還原
  - 新增待辦時沒有狀態按鈕
- **範圍**：只有手機前端。
