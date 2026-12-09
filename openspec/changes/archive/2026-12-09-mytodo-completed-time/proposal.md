## Why

擁有者 2026-12-09 透過 Telebrain 回報：待辦 #42 已完成（completed_at 2026-12-09 17:29），但 `mytodo_list(status="done")` 只印開始時間（2026-12-08 18:24），Telebrain 判斷「今日完成」時把它排除了。原因：`formatTodoLine`（services/mcp/todo_tools.go:332-347）不印 `completed_at`；AI 沒有依完成日查詢的工具；`status=done` 依期限排序且只回 50 筆，最近完成的可能被截掉。

## What Changes

- `mytodo_list` 每行對有完成時間的待辦加上「（完成 YYYY-MM-DD HH:MM）」（台灣時間）。
- 新 MCP 工具 `mytodo_completed(from, to)`：沿用 `ListCompletedTodos`（application/todo/query/list_todos.go:110-149），依台灣時間的完成日篩選（含頭尾、最長 42 天），由新到舊；`to` 省略時等於 `from`。
- `mytodo_list(status="done")` 改依 `completed_at` 由新到舊排序（沒有完成時間的排最後），仍回 50 筆。

## Non-Goals

- 控制台或 Mini App 的畫面。
- 回填舊待辦缺少的完成時間。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `go-todos-mcp-events`：新增「Todo tools expose completion time」。

## Impact

- Affected specs: go-todos-mcp-events
- Affected code: services/mcp/todo_tools.go（formatTodoLine、新工具）、services/mcp/server.go（註冊與工具清單）、database/repository/todo.go（ListByStatus 的 done 排序）、application/todo/query/list_todos.go（沿用）、cmd/server（wire）
- 測試：services/mcp 單元測試、repository 測試、contract-tests