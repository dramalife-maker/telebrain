## Why

開機 hello 與大腦「主對話」行為目前硬綁 `(chat.group_id, thread_id=None)`。當 admin 家用 chat 的每則訊息都帶真實 `message_thread_id`、沒有 `None`／General 這條路時，啟動通知進不到平常看的 thread，且 memory／summary／notify 等 main-only 行為也不會套在實際主場上。

## What Changes

- 新增可選設定 `chat.home_thread_id`（省略或 `null` = 現行行為：主場 thread 為 `None`）。
- 開機 hello 改送到 `(group_id, home_thread_id)`。
- 「是不是主對話」改由統一判定：僅當 `chat_id == group_id` 且已設定非空 `home_thread_id` 時，該 thread 為主場；否則維持 `thread_id == None` 為主場。同群其餘 thread（含 General／`None`）不當主場。
- briefing／memory 注入、`notify_memory_added`、TTL／`/reset` 摘要等 main-only 路徑改吃上述判定。
- `config.example.yaml`／README 補上欄位說明。

## Capabilities

### New Capabilities

- `configurable-home-thread`: 可選 `home_thread_id`、hello 目標、以及與 `group_id` 成對的主場判定契約

### Modified Capabilities

- `thread-scoped-sessions`: `group_id` 在設了 `home_thread_id` 時，主場不再等同 `thread_id=None`
- `explicit-long-term-memory`: 主對話記憶注入／notify 改依主場判定，而非裸 `thread_id` 空值
- `session-reset-summary`: 主對話摘要改依主場判定
- `brain-session-reload`: `/reset` 在主場上的摘要行為與主場判定對齊
- `chat-allowlist`: 設定載入驗證 `home_thread_id`（字面 `1` 禁止等，與既有 `thread_ids` 規則一致）

## Impact

- Affected specs: `configurable-home-thread`（新）；`thread-scoped-sessions`、`explicit-long-term-memory`、`session-reset-summary`、`brain-session-reload`、`chat-allowlist`（修改）
- Affected code:
  - Modified: `src/config.rs`, `src/main.rs`, `src/brain.rs`, `config.example.yaml`, `README.md`
  - New: （無必要新模組；主場判定可為 `config`／`brain` 內 helper）
  - Removed: （無）
