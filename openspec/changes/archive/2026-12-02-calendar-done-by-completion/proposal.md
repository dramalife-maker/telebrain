## Why

擁有者 2026-12-02 發現：總覽看得到今天完成的待辦，行事曆的今天卻沒有。總覽「已完成」依完成日期（`GET /api/todos/completed` 的 `completed_date`）歸類；行事曆把已完成待辦放在期限日期（`GET /api/calendar` 只回期限落在範圍內的 done），沒有期限的已完成待辦完全不出現。擁有者選 A：行事曆的已完成待辦改依完成日期放，與總覽一致。

## What Changes

- 行事曆月格與日期側欄：已完成的待辦放在完成日期（台灣時間），不放在期限日期；沒有期限的已完成待辦也出現在完成那天。
- 未完成（未開始、進行中）的待辦照舊放在期限日期；取消的不顯示；類型篩選照舊套用。
- 行事曆載入月份時另以 `GET /api/todos/completed?from=<格子第一天>&to=<格子最後一天>`（42 天以內）取完成清單並寫入前端資料層；`GET /api/calendar` 回的 done 項目不再用來決定放哪一天。
- 後端 API 不變。

## Impact

- 影響規格：`daily-planning`。
- 影響程式：`views/js/planning/calendar.js`（必要時 `todo-store.js`）、`scripts/test-views.cjs`。
