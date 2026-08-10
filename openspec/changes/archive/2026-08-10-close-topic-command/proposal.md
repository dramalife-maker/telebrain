## Why

`/task` 能開 topic，但關掉只能手動在 Telegram 操作，本地 session 列也會殘留。需要對稱的 admin slash，在 topic 內一次關閉 Telegram topic 並刪除 sessions 列。

## What Changes

- 新增 `/close`：僅在有 `thread_id` 的 topic 內、無參數；僅 admin（既有 slash 閘門）
- Telegram：呼叫既有 `close_thread` / `closeForumTopic`（關閉，不刪除 topic）
- 本地：取消忙碌輪次（若有）→ `close_slot` → `delete_session`；之後同一 topic 再有訊息／再開 → 全新 session
- 拒絕：General（`thread_id` 缺席）、以及 `home_thread_id` 當家主線
- 文案／用法與 README 補上 `/close`

## Capabilities

### New Capabilities

- `close-topic-command`: admin `/close` 關閉目前 topic 並刪除對應 session 列

### Modified Capabilities

- `thread-scoped-sessions`: 對稱說明 topic 可由 slash 關閉（不只開啟）
- `session-persistence`: `/close` 刪列後不得 resume 舊 ACP session
- `configurable-home-thread`: home thread 不可被 `/close` 關閉

## Impact

- Affected specs: close-topic-command（新）, thread-scoped-sessions, session-persistence, configurable-home-thread
- Affected code:
  - Modified: src/commands.rs, src/main.rs, src/brain.rs, README.md
  - Reused without edit: src/chat/telegram.rs, src/db/store.rs
