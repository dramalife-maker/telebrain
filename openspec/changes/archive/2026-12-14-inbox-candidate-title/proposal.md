## Why

從 Telegram 摘要清單或控制台收件匣候選按「加入待辦」時，待辦標題是 `[inbox] 聊天名稱 (id)`，看不出要做什麼。擁有者要待辦有真正的標題，不用訊息第一句。

## What Changes

- 摘要分類（判斷一則訊息是不是待辦）在判斷為是時，同時請 AI 給一個短標題（1–40 字），與候選同交易存入 `inbox_candidates.title`。
- Telegram「Inbox 待確認」清單有標題時顯示標題，取代訊息片段。
- 從候選加入待辦（Telegram 按鈕、控制台）時，待辦標題用候選標題；沒有標題（舊候選、AI 沒給、從建議 Ensure 建立的候選）時用「<聊天名稱> 的訊息」，聊天名稱也沒有時用「收件匣訊息」；不再出現 `[inbox]` 開頭或訊息第一句。內文維持原格式。
- 從建議按「加入待辦」且建議沒有 AI 標題時，同樣改用上述退路。
- migration 1797500000：`inbox_candidates` 加 `title`（dev:dba 已審）。

## Capabilities

### New Capabilities

- `inbox-candidate-title`: 候選的 AI 短標題、清單顯示與待辦標題退路。

### Modified Capabilities

（無）

## Impact

- `services/inbox/classifier.go`、`services/inbox/digest.go`、`domain/inbox/candidate.go`、`domain/inbox/confirm.go`、`domain/inbox/advice_todo.go`、`application/inbox/command/actions.go`、`database/models`、候選 repository、`cmd/rdbms/migrate/files/1797500000_add_inbox_candidate_title.go`、`cmd/rdbms/migrate/files/schema.sql`、`cmd/rdbms/migrate/version.go`、`CHANGELOG.md`。
