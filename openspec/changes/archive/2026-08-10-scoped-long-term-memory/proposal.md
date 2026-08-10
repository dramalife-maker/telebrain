## Why

`memories` 表目前是全站單一清單（08-09 change `explicit-long-term-memory` 的刻意決策，理由是「單人 gateway」），沒有 chat/thread 維度。實際使用後發現記憶有兩種性質：跨所有 chat 都成立的全域偏好、以及只跟特定 thread 上下文相關的約定。全域清單導致後者會外洩到不相關的 chat/thread，需要補上 scope。

## What Changes

- `memories` 表新增 nullable `chat_id`、`message_thread_id` 欄位；`chat_id IS NULL` 代表全域記憶。表目前無資料，不需 backfill migration。
- MCP `memory_add` 一律寫入呼叫當下的 `chat_id`/`message_thread_id`（thread-scoped），不能寫全域。
- Slash `/remember add [--global] <文字>` 新增 `--global` flag；不帶時預設寫當前呼叫的 chat/thread，帶 `--global` 時寫 `chat_id=NULL, message_thread_id=NULL`。
- MCP `memory_remove` 只能刪「呼叫當下 chat_id/thread_id 完全相符」的記憶，不能刪全域或其他 thread 的記憶。
- Slash `/remember remove <id>` 維持可刪除 `/remember list` 顯示範圍內的任何 id（全域 + 當前 thread），不額外加保護。
- `memory_list` / `/remember list` 只回傳「全域 + 呼叫當下 chat/thread 自己的」記憶，每筆標示是否為全域；不提供跨 thread 的管理視角查詢。
- 新 main-chat session 開場注入的記憶清單，從「全部記憶」改為「全域 + 該 session 自己 chat/thread 的記憶」。
- `memory_add` 成功後的 live-session 通知（`notify_memory_added`）依新增記憶的 scope 分流：全域記憶維持廣播給所有目前 live 的 main-chat session（既有行為不變）；thread-scoped 記憶只通知「與該記憶 chat_id/thread_id 完全相符、且本身是 live 的 main-chat session」，其餘 session 不收到通知。
- `MEMORY_MAX_COUNT` 由 50 調整為 100，且上限判斷從「全站共用一個計數」改為「每個 scope 各自計數」（全域額度 100 筆，每個 thread 各自 100 筆，互不排擠）。`MEMORY_MAX_CHARS`（800 字元）不變。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `explicit-long-term-memory`: 記憶條目新增 chat/thread scope 維度；`memory_add`/`memory_remove`（MCP）的讀寫範圍收斂為呼叫當下 scope；`/remember` 新增 `--global` flag；session 注入內容與 live-add 通知依 scope 過濾；筆數上限改為 per-scope 且由 50 調整為 100。

## Impact

- Affected specs: `explicit-long-term-memory`
- Affected code:
  - Modified:
    - src/db/schema.sql
    - src/db/userdata.rs
    - src/mcp/tools.rs
    - src/commands.rs
    - src/brain.rs
    - README.md
