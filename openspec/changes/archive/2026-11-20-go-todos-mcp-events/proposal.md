## Why

Go 改寫的骨架與資料層已就緒（`go-skeleton`、`go-data-parity`），但待辦、MCP 與即時事件尚未搬移，`contract-tests/` 中這三類測試在 Go 版仍失敗。待辦是大腦、控制台與外部同步共用的核心資料，MCP 是大腦唯一的寫入途徑，SSE 是控制台的更新機制；先搬這三塊，後續的 Telegram 對話與收件匣才有可依賴的寫入與通知管道。

## What Changes

- 待辦與待辦類型：依 `go-structure.md` 建立 `application/{todo,todotype}`（command、query、dto）、`domain/todo`、`database/models` 與 `controllers/todo`，提供與 Rust 版相同的 `/api/todos`、`/api/todos/{id}`、`/api/todos/completed`、`/api/todo-types`、`/api/todo-types/{id}` 行為（路徑、JSON 欄位、狀態碼、驗證、轉為進行中自動填入開始時間、完成時間、來源、參數合併規則）。
- MCP：在同一個 HTTP listener 掛上 Streamable HTTP MCP 端點（token 驗證與 Rust 版相同），先提供待辦工具 `mytodo_add`、`mytodo_list`、`mytodo_update`、`mytodo_start`、`mytodo_complete`、`mytodo_cancel`、`mytodo_type_list`；工具呼叫 `application/todo` 的 command／query，成功回傳與 Rust 版相同格式的確認卡。
- 即時事件：`services/events` 事件中心與 `GET /api/events`（hello、25 秒 ping、16 條上限、落後時 resync、同一主題 200 毫秒合併）。Go 版不使用 SQLite update hook，改由 `application` 的 command 在交易提交後發布主題；本次發布 `todos` 主題。

## Non-Goals

- 其他 MCP 工具（排程、記憶、收件匣、送訊息等）與其他事件主題的來源（隨各子系統搬移時加入）。
- 外部同步引擎、控制台前端內嵌。
- Telegram 對話與大腦。

## Capabilities

### New Capabilities

- `go-todos-mcp-events`：Go 版待辦 API、MCP 待辦工具與事件推送需與 Rust 版行為一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-todos-mcp-events（新）
- Affected code（go-rewrite 分支）:
  - New: application/todo/、application/todotype/、domain/todo/、controllers/todo/、controllers/events/、services/mcp/、services/events/、database/models 中的待辦相關模型、對應測試
  - Modified: routers/、cmd/server/wire.go
  - Removed: none
