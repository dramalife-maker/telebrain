## Why

擁有者 2026-12-01 發現：對已完成的待辦（或總覽「已完成」區的項目）按右鍵「編輯」，編輯器的開始日期與時間是空的。原因是 `views/js/planning/todos.js` 的 `findPlanningTodo` 找不到未完成清單裡的那筆時，從日曆資料拼一個新物件，只抄了 id、標題、內文、類型、狀態、到期，漏了開始、參數、完成時間、來源；也不找 `overviewCompletedTodos`。資料庫沒有被清，只是顯示錯。後端沒有「依 id 取一筆待辦」的控制台 API（應用層已有 `GetTodo`，給 MCP 用）。

## What Changes

- 新增 `GET /api/todos/{id}`：回傳單筆待辦，欄位與 `GET /api/todos` 的每一筆相同（含 `completed_at`）；找不到回 404「找不到待辦」；同 `/api/todos` 群組的 `RequireRunning`。
- 前端打開待辦編輯器（右鍵「編輯」、點標題，各頁一致）時，一律先用這支 API 取最新完整資料再填欄位；取得失敗時不打開編輯器、顯示錯誤。拼物件的 fallback 只留給右鍵選單本身（狀態、類型子選單），不再餵給編輯器。
- 存檔仍用 `PATCH /api/todos/{id}`，比對基準改為 API 取得的那份資料。

## Non-Goals

- 後端寫入改成只更新有帶的欄位或加版本檢查（同時修改互蓋問題另案）。
- 總覽勾選框取消勾選時回到原狀態（擁有者未決定）。

## Impact

- 影響規格：`daily-planning`。
- 影響程式：`routers/console.go`、`controllers/todo`、`views/js/planning/todos.js`（及呼叫編輯器的 `overview.js`、`calendar.js`）、`scripts/test-views.cjs`、契約測試。
