## Why

一般對話的 ACP session 逾時或 `/reset` 後若開成新 session，大腦只剩 briefing 與 system prompt，談話脈絡會丟。需要在關掉前留下可覆寫摘要，讓新 session 能延續進行中的上下文，且不記錄每一則訊息。

## What Changes

- TTL 到期或 `/reset` 關閉一般對話（`thread_id` 為空）session 前，對當前 ACP session 產出一段可覆寫摘要並寫入 `sessions.summary`
- 新建底層 session（resume 失敗或強制開新）時，在既有 system prompt／briefing 注入序列之後注入該摘要（若有）
- resume 成功時不注入摘要（CLI transcript 仍在）
- 摘要過程對使用者靜默；失敗或超時不擋關閉，保留既有 summary（若有）

## Capabilities

### New Capabilities

- `session-reset-summary`: 一般對話在關閉前摘要、持久化、於新 session 注入；不含逐則訊息紀錄與長期 memory 工具

### Modified Capabilities

- `brain-session-reload`: `/reset` 在一般對話關閉前須先嘗試摘要
- `session-persistence`: `sessions` 列可持久化可覆寫的 `summary` 欄位

## Impact

- Affected specs: `session-reset-summary`（新）、`brain-session-reload`、`session-persistence`
- Affected code:
  - Modified: `src/db/schema.sql`, `src/db/store.rs`, `src/brain.rs`, `src/sessions.rs`, `README.md`
  - New: （無必要新模組；摘要流程掛在既有 `ensure_slot`／`reload_session`／TTL 關閉路徑）
  - Removed: （無）
