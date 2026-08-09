## Why

本機 spike（`scripts/spike_private_chat_topics.ps1`）已確認：在 bot `has_topics_enabled=true` 時，`createForumTopic`／帶 `message_thread_id` 的 `sendMessage` 可對**私聊**成功。operator 已把 `group_id` 設成私聊當家，但文件與開機 preflight 仍宣稱「此處無法開任務 topic」，且 `/task` 回覆／用法文案硬寫「群組」。需要把契約改成：私聊在 topics mode 下與 forum 一樣可用 `/task` 開 thread。

## What Changes

- 開機 preflight：私聊且 `getMe.has_topics_enabled` 時視為可開 task topic（info／通過），不再警告「無法開任務 topic」；非 forum 的群／超群仍維持 TopicsUnavailable 警告。
- `/task`：在私聊（以及已支援的 forum）下指令當下的 chat 呼叫既有 `open_thread`（`createForumTopic`）；失敗時回傳既有錯誤字串。
- 用法／確認回覆／大腦 briefing／README／example：去掉「只能群組／私聊不能 task」的過時表述；註明 BotFather 須開私聊 forum topic mode。
- 保留 spike 腳本供人工回歸（不進 CI）。

## Capabilities

### New Capabilities

- `private-chat-task-topics`: 私聊在 bot topics mode 下可 `/task` 開 topic 的契約與 preflight／文件對齊

### Modified Capabilities

- `group-id-preflight`: 私聊 + `has_topics_enabled` 不再當成「無法開任務 topic」
- `thread-scoped-sessions`: `/task` 開 topic 不限 forum 群組文案／範圍（仍限下指令當下的 chat）
- `task-project-routing`: 確認回覆不假設「目前群組」專用

## Impact

- Affected specs: `private-chat-task-topics`（新）；`group-id-preflight`、`thread-scoped-sessions`、`task-project-routing`（修改）
- Affected code:
  - Modified: `src/chat/telegram.rs`, `src/main.rs`, `src/commands.rs`, `src/brain.rs`, `README.md`, `config.example.yaml`
  - New: （無必要；spike 已在 `scripts/spike_private_chat_topics.ps1`）
  - Removed: （無）
  - Reference: `scripts/spike_private_chat_topics.ps1`

