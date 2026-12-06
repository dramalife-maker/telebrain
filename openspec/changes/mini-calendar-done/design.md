## Context

- 桌面 `views/js/planning/calendar.js`：
  - `calendarItemsOn`／`getDayTodos` 只把未完成、未取消的待辦放在行事曆 API 給的日期。
  - 另外以 `GET /api/todos/completed?from&to`（格子範圍）取已完成待辦（`calendarDoneTodos`），放在 `completed_date`、時間用 `completed_time`、標記 ✓。
- 手機 `views/mini/calendar.js` 只用 `/mini/api/calendar` 的 items，已完成的留在原日期、加刪除線。
- `/mini/api/todos/completed` 已在白名單；`todoStoreReplaceCompleted`／`todoStoreRecords(todoStore.completedIds)` 在 shared 的 todo store 可用。注意待辦頁的已完成區也用同一份 store（7 天範圍），兩邊共用時必須互不覆蓋，例如行事曆的已完成資料另存一份。

## Decisions

- `miniCalendarShow` 同時取 `/calendar` 與 `/todos/completed`（同一 from／to），兩個請求並行。已完成的資料存在行事曆自己的狀態，不覆蓋待辦頁的已完成清單。
- 某日的項目：
  1. 行事曆 API 的排程照舊顯示。
  2. 行事曆 API 的待辦：只顯示目前狀態不是 `done`、`cancelled` 的。
  3. 已完成待辦：`completed_date` 等於該日的，時間用 `completed_time`（沒有就「全天」），標題前加 ✓，用淡色樣式。
  4. 同一待辦只出現一次，依時間排序。
- 格子標點：上述三類任何一類有項目就標。
- 點已完成的列仍打開待辦編輯面板。

## Implementation Contract

- **行為**：見 `mini-app-ui`「Mini App calendar tab」的修改。
- **驗收**：`scripts/test-mini.cjs` 涵蓋：
  - 已完成移到完成日並打 ✓
  - 到期日不再顯示已完成
  - 沒有到期日的已完成出現在完成日
  - 已取消不顯示
  - 待辦頁的已完成清單不受影響
- **範圍**：只有手機前端。
