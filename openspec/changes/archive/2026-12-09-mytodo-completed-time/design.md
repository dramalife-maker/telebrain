## Context

- `mytodo_list`：services/mcp/todo_tools.go:81-101 → `ListTodosByStatus`（application/todo/query/list_todos.go:66-83）→ `ListByStatus`（database/repository/todo.go:226-231，`todoOrder` 依期限、id，上限 `StatusListLimit`=50）。
- `formatTodoLine`：services/mcp/todo_tools.go:332-347，只印編號、狀態、標題、類型、開始、期限、params。
- `completed_at`：變成 done 時寫入、離開 done 時清除（application/todo/command/update_todo.go:121-132）。
- `ListCompletedTodos`：依台灣日期範圍、最長 42 天，錯誤為 `*dto.InvalidRangeError`；控制台 `GET /api/todos/completed` 已在用。
- `completedSelect`（todo.go:238-239）已有 `ORDER BY t.completed_at DESC, t.id DESC`，對應索引 idx_todos_completed。

## Decisions

- 行格式：`completed_at` 不為空時，在期限之後、params 之前加 `（完成 YYYY-MM-DD HH:MM）`（`taipei.In` 轉換）；適用 `mytodo_list` 與 `mytodo_completed`。
- `mytodo_completed`：
  - 參數：`from`（必填，YYYY-MM-DD）、`to`（選填，省略＝from）。
  - 呼叫 `ListCompletedTodos`；輸出每行同 `formatTodoLine`；沒有結果回「這段期間沒有完成的待辦。」；範圍錯誤回「錯誤：<InvalidRangeError.Message>」。
  - 工具說明：「依完成日（台灣時間）列出已完成的待辦，判斷『今天完成』請用這個。最長 42 天。」
  - 註冊在常駐工具清單與短暫執行的唯讀工具清單（`ShortLivedTools`）；不加入同事群組工具組。
- `status=done` 排序：`ListByStatus` 在 status 為 `done` 時改用 `ORDER BY t.completed_at IS NULL, t.completed_at DESC, t.id DESC`；其他 status 不變。
- `mytodo_list` 工具說明補一句「要找某天完成的待辦用 mytodo_completed」。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - services/mcp 單元測試：done 行含完成時間、非 done 不含；`mytodo_completed` 單日、範圍、`to` 省略、無結果、超過 42 天、from 晚於 to。
  - repository 測試（暫存 DB）：done 依完成時間新到舊、無完成時間排最後、上限 50。
  - 工具清單測試：常駐與短暫執行清單含 `mytodo_completed`，同事群組不含。
  - 契約測試（`GOWORK=off`）。