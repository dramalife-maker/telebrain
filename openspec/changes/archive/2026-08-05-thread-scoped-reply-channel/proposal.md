## Why

Agent 的回覆訊息目前完全由 `Brain`/`Executor` 被動收集串流文字後代送，永遠是 plain text，agent 無法指定格式（粗體、連結等）。要讓 agent 能主動決定送出格式，勢必要新增一個 agent 能主動呼叫的送出管道；但釐清這個管道要怎麼跟正在跑的 session 對應時，發現真正的根源是 `Brain` 是唯一橫跨所有 chat/thread 的常駐 session（`Executor` 則本來就是每個 topic 各自一個 session），這個不對稱讓「這次呼叫該送到哪個 chat/thread」在 Brain 跟 Executor 之間要分別處理。把 Brain 併入 Executor 已有的 session-per-thread 模型後，這個不對稱消失，也讓 agent 主動送出訊息的機制可以只用一套邏輯處理。

## What Changes

- 新增 `send_message` MCP 工具：agent 呼叫它才算真正送出一則 Telegram 回覆，被動輸出的文字不再被當成回覆內容。工具參數含 `chat_id`、`thread_id`、`text`、`format`（`plain`/`markdown`/`html`，預設 `plain`，每輪重置不跨輪持續）。
- `send_message` 掛在既有的 `telebrain-mcp` server 上，不另開新 server。呼叫時把內容寫進該 server process 自己的記憶體字典（不落 DB，因為內容是單輪次、活不過幾秒），並在既有 ASGI app 上加一條內部 HTTP 路由（沿用既有 bearer token 保護），讓擁有該 session 的一方在該輪 prompt 結束後把內容 pop 回來、套用既有的 envelope／逾時安全網邏輯後再送出。
- **BREAKING**：`Brain` 併入 `Executor` 已有的「session-per-thread」模型——不再區分「常駐大腦」與「工人」，每個 `(chat_id, thread_id)` 各自對應一個 ACP session。一般對話對應 `(chat_id, thread_id=None)`；任務對應 `(chat_id, topic_id)`。
- **BREAKING**：agent 端不再能呼叫 `dispatch` 開新 topic 或用 `resume_run` 接續舊 topic 派工——這兩個能力從 agent 可用的 MCP 工具清單移除。新 topic 一律由使用者在群組內用 slash 指令觸發，且只能開在下指令當下所在的群組，不能跨群指定。既有 `dispatch` 底層實作（開 topic、建 run 等）是否重用於新的 slash 指令路徑，留待 design.md 依實作情況決定，不在此預先假定整段程式碼要刪除。
- `/reset` 指令的語意調整：不再是「重載唯一那條常駐大腦 session」，改成「重載下指令當下所在 `(chat_id, thread_id)` 對應的那個 session」。
- `ChatAdapter.send()`／`edit()` 簽章加一個 `format` 參數；`TelegramAdapter` 內部轉成 python-telegram-bot 的 `parse_mode`（`markdown` → `MarkdownV2`、`html` → `HTML`、`plain` → 不帶）。
- 白名單驗證（`config.chat.allowed`）不變動，維持在既有的 `TelegramAdapter._on_message()` 收訊息當下把關；`send_message` 不需要重複驗證，因為能呼叫到它的 session 本來就只可能來自已通過白名單的 chat。

## Capabilities

### New Capabilities

- `thread-scoped-sessions`: 每個 `(chat_id, thread_id)` 各自對應一個常駐 ACP session 的登記與生命週期模型，取代原本 Brain（單一常駐）與 Executor（per-run）並存的兩套機制；新 topic 只能由 slash 指令在當下群組觸發。
- `agent-reply-channel`: agent 透過新的 `send_message` MCP 工具主動決定回覆內容與格式（plain/markdown/html），並經 `ChatAdapter` 送出 Telegram；被動串流文字不再是回覆內容。

### Modified Capabilities

- `dispatch-run-continuation`: agent 端呼叫 `dispatch` 開新 topic、以及用 `resume_run` 接續舊 topic 派工這兩個能力移除；原本由它負責的「同一 topic 接續派工」改由 `thread-scoped-sessions` 的常駐 session 直接接續對話取代。
- `brain-session-reload`: `/reset` 的重載對象從「唯一的常駐大腦 session」改成「下指令當下所在 chat/thread 對應的 session」。

## Impact

- Affected specs: `thread-scoped-sessions`（新增）、`agent-reply-channel`（新增）、`dispatch-run-continuation`（修改，多項既有 requirement 移除）、`brain-session-reload`（修改）
- Affected code:
  - Modified: `src/telebrain/brain.py`, `src/telebrain/executor.py`, `src/telebrain/mcp/tools.py`, `src/telebrain/mcp/server.py`, `src/telebrain/chat/base.py`, `src/telebrain/chat/telegram.py`, `src/telebrain/commands.py`, `src/telebrain/__main__.py`, `src/telebrain/agents/base.py`, `src/telebrain/db/store.py`, `README.md`
  - New: 用於管理 `(chat_id, thread_id)` → session 登記表的模組（確切檔名與資料結構留待 design.md 決定）
  - Removed: agent 端可呼叫的 `dispatch` MCP 工具本身；底層實作是否保留供 slash 指令重用留待 design.md 決定
