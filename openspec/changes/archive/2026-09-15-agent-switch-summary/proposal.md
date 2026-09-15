## Why

`/agent` 會關掉舊 ACP session 再開新的。新 agent 拿不到進行中工作的脈絡。關閉前摘要已存在，但只掛在主對話的 TTL 與 `/reset`，切 agent（含 topic 交接）用不到。

## What Changes

- 成功的 `/agent` 在關閉仍活著的 session 前，先做與 TTL／`/reset` 相同的關閉前摘要，寫入該 key 的 `sessions.summary`
- 主對話與 topic 都摘要、都注入；切 agent 是把同一份工作交給另一個 backend
- 新 session 在系統 prompt（主對話另含 briefing／長期記憶）之後注入剛寫入或既有的非空 `summary`
- 摘要對使用者靜默；失敗、超時、空白不擋切換，也不清掉既有 summary
- 非法或缺失的 `/agent` 名稱仍不摘要、不關 session

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `switch-agent`: 成功切換前先對該 `(chat_id, thread_id)` 的活 session 做延續摘要，重建後注入 `sessions.summary`；主對話與 topic 皆然
- `session-reset-summary`: `/agent` 成為關閉前摘要的觸發條件之一，且此觸發不限主對話；失敗政策沿用既有軟失敗

## Impact

- Affected specs: `switch-agent`、`session-reset-summary`
- Affected code:
  - New: （無）
  - Modified: `src/brain.rs`、`README.md`
  - Removed: （無）
