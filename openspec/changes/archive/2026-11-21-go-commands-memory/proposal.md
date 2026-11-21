## Why

`contract-tests-batch2`（main 80e2aa9）在 Rust 版全綠，但 Go 版第二批 18 個測試全部失敗：Go 版尚未支援斜線指令、長期記憶與重置摘要。這些是使用者每天會用到的功能，Go 版要能取代 Rust 版必須先補齊。

## What Changes

- 斜線指令：管理員檢查、`/help`、`/reset`、`/remember`（新增、列出、刪除，含用法提示與不可見 id 拒絕），行為與文字比照 Rust 版 `src/commands.rs`。
- 長期記憶：`memories` 資料表的讀寫（application／domain／repository）、`/api/memories`、MCP `memory_add`／`memory_list`／`memory_update`／`memory_remove`，含內容長度與每個範圍的數量上限、chat／thread 範圍。
- session 注入：新的主聊天 session 依序收到 briefing、可見記憶清單、上次摘要；記憶清單只送到設定的主場；非主聊天或無可見記憶時不送。
- 重置摘要：`/reset` 時先請 agent 產生摘要（摘要回合中的 `send_message` 不送出），存入 session 後立即開新 session 並注入；摘要失敗不阻擋重置也不清除舊摘要；非主聊天 key 不做摘要；主場 thread 只摘要主場。
- `/api/sessions` 比照 Rust 版。
- 寫入 memories 時發布對應事件主題（`memory`），sessions 寫入發布 `sessions`。

## Non-Goals

- TTL 到期摘要、resume 成功不重注入、`/agent` 切換摘要、新增記憶通知進行中 session（第二批未涵蓋，之後另補測試再搬）。
- 其他斜線指令（`/task`、`/agent`、`/project`、`/system`、`/close`、`/whoami`），除非第二批測試需要。

## Capabilities

### New Capabilities

- `go-commands-memory`：Go 版斜線指令、長期記憶、session 注入與重置摘要需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-commands-memory（新）
- Affected code（go-rewrite 分支）:
  - New: application/memory/、domain/memory/、controllers/memory/、controllers/session/、services/brain 的指令與注入、services/mcp 的記憶工具、必要的 migration、對應測試
  - Modified: services/brain/、services/telegram/、routers/、cmd/server/wire.go
  - Removed: none

