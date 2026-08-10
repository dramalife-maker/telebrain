## Why

`/close` 在私聊呼叫 `closeForumTopic` 會被 Telegram 拒絕（僅支援 forum 超群）。官方文件允許私聊用 `deleteForumTopic`。

## What Changes

- 私聊 `close_thread` 改呼叫 `deleteForumTopic`；forum 超群仍用 `closeForumTopic`
- 更新 `close-topic-command` 規格與 README 說明此分流
- **BREAKING**（私聊語意）：Telegram 端會刪除該 topic 及其訊息，不再是「關閉可 reopen」

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `close-topic-command`: 私聊結束 topic 改為 `deleteForumTopic`

## Impact

- Affected specs: close-topic-command
- Affected code:
  - Modified: src/chat/telegram.rs, README.md
  - Tests: src/chat/telegram.rs（若有／可加分類 helper 單元測試）
