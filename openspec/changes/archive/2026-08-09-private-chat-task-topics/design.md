## Context

Spike PASS（2026-08-09，`scripts/spike_private_chat_topics.ps1`）：

| 步驟 | 結果 |
| --- | --- |
| getMe | PASS |
| has_topics_enabled | PASS（true） |
| createForumTopic(private chat_id) | PASS |
| sendMessage(message_thread_id) | PASS |
| closeForumTopic | SKIP（非阻擋） |

IMPLICATION：telebrain 既有 `TelegramAdapter::open_thread` → `create_forum_topic` 路徑在私聊可行，前提是 bot 已開私聊 forum topic mode。

現況落差：`ForumCheck::TopicsUnavailable` 對所有 `!is_forum`（含私聊）warn「無法開任務 topic」；`/task` 成功回覆與 `TASK_USAGE` 寫死「群組」。

## Goals / Non-Goals

**Goals:**

- 私聊 + `has_topics_enabled`：preflight 不誤報無法開 topic；`/task` 可在該私聊開 thread 並跑既有 session 流程。
- Forum 群：行為不變（仍要 admin + manage topics）。
- 非 forum 的群／超群：仍不可開 topic；preflight 警告維持。
- 文件／文案與 spike 結論一致。

**Non-Goals:**

- 不實作 bot 替使用者「強制開啟」BotFather topics mode（只能偵測／文件說明）。
- 不改 `/task` 開在「下指令當下 chat」的範圍（不改成永遠開在 group_id）。
- 不把 spike 納入 CI。
- 不處理 closeForumTopic 清理策略（spike SKIP 可接受）。

## Decisions

### 以 getMe.has_topics_enabled 區分私聊能力

`is_forum==false` 時再查 bot 的 `has_topics_enabled`（啟動 preflight 時 `getMe`，可快取在 adapter）：

- 私聊 + enabled → `ForumCheck::PrivateTopicsReady`（或同等）：info log，啟動繼續。
- 其他非 forum → `TopicsUnavailable`：既有 warn。

備選：對所有非 forum 都嘗試 createForumTopic 探測 — 拒絕（有副作用、開機慢）。

### `/task` 實作以既有 open_thread 為準

不另寫私聊專用 API；失敗（例如未開 topics mode）由 `open_thread` 錯誤回給使用者。單元測試以假 adapter／純函式測 preflight 分類即可；真實私聊回歸靠 spike。

### 文案

- `TASK_USAGE`／成功回覆：改「目前這個聊天」類中性用語，不寫死群組。
- briefing：允許說明私聊亦可 `/task`（若 bot 已開 topics mode）。

## Implementation Contract

**Behavior**

- 私聊 `group_id`、`has_topics_enabled=true`：preflight 成功且**不**出現「無法開任務 topic」警告；log 可註明私聊 topics 可用。
- 同條件下使用者在該私聊送 `/task …`：呼叫 `createForumTopic` 成功則開 session 並回傳含 thread id 的確認（用語不限「群組」）。
- `has_topics_enabled=false` 的私聊：preflight 可仍 warn 無法開 topic；`/task` 開 topic 失敗時回錯誤字串。
- Forum：維持 manage-topics 硬檢查。

**Interface**

- 擴充 `ForumCheck`（或等效）表達 PrivateTopicsReady。
- `preflight` 簽名不變。
- Spike：`scripts/spike_private_chat_topics.ps1` 保留。

**Failure modes**

- createForumTopic API 失敗 → `/task` 回「開新 topic 失敗：…」（既有）。
- getMe 失敗 → preflight Err（既有 API 失敗路徑）。

**Acceptance**

- 單元：`check_forum_rights`／preflight 分類真值表（forum／private+enabled／private+disabled／non-forum group）。
- 文案測試或字串斷言：TASK_USAGE／成功模板不含「只能…群組」誤導。
- `cargo test` 通過。
- 文件指向 spike 與 BotFather topics mode。

**Scope**

- In：telegram preflight 分類、`/task` 文案、briefing／README／example、spec 對齊。
- Out：CI spike、改 open 目標 chat、自動開 BotFather 設定。

## Risks / Trade-offs

- [Risk] Bot API 再次對私聊 topic 回歸壞掉 → Mitigation：保留 spike；失敗時 `/task` 錯誤可見。
- [Risk] 使用者未開 topics mode 仍期望 `/task` → Mitigation：README + preflight warn。
- [Risk] 私聊 General／home_thread 與 `/task` 新 thread 並存造成混淆 → Mitigation：既有 session key 分離；文件一句即可。

## Migration Plan

1. 確認 BotFather 私聊 topics mode（spike PASS 即證）。
2. 部署本 change；無需 DB 遷移。
3. Rollback：還原 preflight／文案即可（API 能力仍在）。

## Open Questions

（無 — spike 已收斂。）

