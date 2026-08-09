## Context

`TelegramAdapter::preflight` 對 `chat.group_id` 呼叫 `check_forum_rights`：`!is_forum` 直接 `bail`。私聊的 `ChatFullInfoKind::Private` 永遠 `is_forum=false`，因此無法當 `group_id` 啟動。

`/task` 仍依賴 `open_thread`／forum topics；本 change 只放寬**開機**檢查，不實作私聊開 topic。

## Goals / Non-Goals

**Goals:**

- 非 forum `group_id` 可成功通過 preflight 並完成啟動（含 hello）。
- forum `group_id` 行為不變：缺 Topics／非管理員／無 Manage Topics → 啟動失敗。
- 非 forum 時有可觀察警告（log；可選寫入 hello 一行）。

**Non-Goals:**

- 不讓 `/task` 在私聊／非 forum 開出 topic。
- 不改 `home_thread_id` 語意。
- 不對其他 `allowed` chat 做開機 preflight。

## Decisions

### 非 forum → Ok + warn，不是 soft-error 之後再崩

`check_forum_rights` 改回傳成功／失敗；成功時區分 `TopicsReady` vs `TopicsUnavailable`。`preflight` 對後者 `tracing::warn!` 後 `Ok(())`。

備選：完全跳過 getChatMember — 拒絕；仍要確認 chat 可 `get_chat`，且 forum 路徑仍需 member 權限欄位。

### 警告是否進 hello

僅 log 即可（最小）；hello 已有 bypass 警告模式可仿，但非必須。本 change：**只 log**，不改 hello 字串，避免與 bypass 文案糾結。

### forum 路徑維持 fail-fast

`is_forum && (!admin || !can_manage_topics)` 仍 Err，啟動中止。

## Implementation Contract

**Behavior**

- Private／非 forum `group_id`：啟動不因 Topics 失敗；log 含 conversation_id 與「無法開任務 topic」語意。
- Forum 且權限齊：log「群組檢查通過」類訊息（可維持現有）。
- Forum 缺權限：啟動失敗，錯誤訊息與今日同類。

**Interface**

- `check_forum_rights(...) -> Result<ForumCheck, Error>`（或同等 enum）；`ForumCheck::{TopicsReady | TopicsUnavailable`。
- `preflight` 簽名不變：`Result<(), ChatError>`。

**Failure modes**

- `get_chat`／`get_me`／`get_chat_member` API 失敗仍 Err（不變）。
- 非 forum 不檢查 admin／manage_topics。

**Acceptance**

- 單元測試：`is_forum=false` → Ok(TopicsUnavailable)；forum 三條件真值表維持。
- `cargo test` 通過。
- README 註明非 forum `group_id` 可啟動但 `/task` 不可用。

**Scope**

- In：telegram preflight／check_forum_rights、測試、README／example 一句。
- Out：`/task` 私聊支援、改 hello、改其他 chat 的檢查。

## Risks / Trade-offs

- [Risk] 使用者把 `group_id` 設私聊後對 `/task` 困惑 → Mitigation：warn log + README。
- [Risk] 非 forum 群（未開 Topics 的 supergroup）也會放行 → Mitigation：刻意允許；要開 topic 須自行開 Topics 並重啟以通過 forum 路徑檢查。

## Migration Plan

部署後即可；無需 DB／設定遷移。先前無法啟動的私聊 `group_id` 重啟即過。

## Open Questions

（無）

