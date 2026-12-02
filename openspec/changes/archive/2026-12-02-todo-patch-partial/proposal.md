## Why

`PATCH /api/todos/{id}`（`application/todo/command/update_todo.go`）先 `Get` 整筆、在記憶體套 patch，再由 `database/repository/todo.go` 的 `Replace` 把 title、content、type_id、start_at、due_at、status、completed_at 全部寫回。讀與寫之間沒有 transaction，也沒有版本檢查：控制台與大腦（MCP）同時改同一筆時，後寫的一方會用舊快照蓋掉對方剛改的欄位。擁有者 2026-12-02 決定改成只寫有帶的欄位，並要求不得有 SQL injection。

## What Changes

- 更新改為在單一 transaction 內：讀現況 → 依 patch 算出要變的欄位與衍生值（變成 doing 且無開始時補開始、完成時間的 keep／now／clear、開始不晚於到期、類型存在、參數合併）→ 只 `UPDATE` 有變的欄位與 `updated_at`。沒帶的欄位不出現在 SQL 裡。
- SQLite 上以寫入鎖開始 transaction（例如 `BEGIN IMMEDIATE` 或等效做法），讓兩個更新不會同時讀到同一份舊值。
- SQL 只用參數綁定傳值；欄位名稱只能來自程式內固定的白名單常數，任何請求內容都不能變成 SQL 識別字或 SQL 片段。
- MCP 改狀態（`SetTodoStatus`／`repository.SetStatus`）一併檢查：只寫 status、start_at、completed_at、updated_at，並在同一 transaction 內判斷。
- 補路由順序測試：`GET /api/todos/completed` 不被 `GET /api/todos/:id` 攔截。
- API 行為（請求格式、回應、錯誤訊息、驗證規則）不變。

## Non-Goals

- 樂觀鎖／版本號（擁有者選只寫有帶欄位）。
- 總覽勾選框取消勾選回到原狀態（擁有者未決定）。

## Impact

- 影響規格：`daily-planning`。
- 影響程式：`application/todo/command/update_todo.go`、`domain/todo`（Replacement 改成部分欄位描述）、`database/repository/todo.go`、相關單元與契約測試。
