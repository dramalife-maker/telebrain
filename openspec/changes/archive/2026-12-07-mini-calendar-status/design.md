## Context

- `views/mini/calendar.js` 的 `miniCalendarItemRow` 畫每一列：時間、標題、排程的「排程」標籤。已完成待辦已放在完成日並打 ✓（`mini-calendar-done`）。
- 「今天」以台灣時區計算（`memoryToday()`／`miniCalendar.today`）。
- 原型：`dist/proto/mini-calendar-status.html` 的 A。

## Decisions

- 每列的狀態依待辦紀錄判斷，優先順序如下：
  1. `done` → 「已完成」
  2. 到期日早於今天（字串比較 `YYYY-MM-DD`）→ 「逾期」
  3. `doing` → 「進行中」
  4. 其餘 → 「未開始」
- 已取消的待辦本來就不顯示。
- 標籤放在列的最右邊，排程維持「排程」。
- CSS 新增四種標籤樣式，深淺色各一套，顏色照原型。

## Implementation Contract

- **行為**：見 spec delta。
- **驗收**：`scripts/test-mini.cjs` 涵蓋「Todos show their status labels」「Future todos show not started or in progress」，既有行事曆情境照舊通過，深色主題下標籤可辨識。
- **範圍**：只有手機前端。
