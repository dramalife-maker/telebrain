## 1. 實作

- [x] 1.1 落實 Requirement「Calendar places done todos on their completion date」：`calendar.js` 載入月份時以格子範圍（42 天內）呼叫 `GET /api/todos/completed?from&to`，結果寫入前端資料層；月格與側欄的 done 一律依 `completed_date` 放置，`GET /api/calendar` 的 done 項目不再決定日期；未完成照舊依期限；未排日期清單不含 done；類型篩選照舊。從行事曆改狀態後依既有 reload 機制更新位置（例如改成完成就移到今天）。驗證：test-views 涵蓋規格三個情境、改狀態後位置更新、月格與側欄數字一致；既有行事曆情境通過（只調整假資料路由，不放寬斷言）。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `scripts/test-views.cjs` 通過；`make build` 通過。
