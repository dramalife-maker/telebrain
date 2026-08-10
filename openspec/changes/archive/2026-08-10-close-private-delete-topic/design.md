## Context

Bot API：`createForumTopic`／`deleteForumTopic` 支援私聊；`closeForumTopic` 僅 forum 超群。`/close` 在私聊當家會失敗。

## Goals / Non-Goals

**Goals:**

- 私聊 `/close` 成功結束 Telegram 端 topic（`deleteForumTopic`）並照舊刪 session
- 超群 forum 行為不變（`closeForumTopic`）

**Non-Goals:**

- 不改 admin／home／General 拒絕規則
- 不新增 `/reopen`
- 不升級 teloxide（已有 `delete_forum_topic`）

## Decisions

### 以 chat_id 正負分流 API

`conversation_id` 解析為 `i64`：`> 0` 視為私聊 → `delete_forum_topic`；否則 → `close_forum_topic`。與 Telegram id 慣例一致，免多一次 `getChat`。

### 適配器仍叫 `close_thread`

對外契约不變；Telegram 實作內部分流。成功回覆文案可維持「已關閉」，README 註明私聊為刪除。

## Implementation Contract

**Behavior**

- 私聊 topic `/close` → `deleteForumTopic` 成功後刪 session
- 超群 forum topic `/close` → `closeForumTopic` 成功後刪 session

**Interface**

- `TelegramAdapter::close_thread` 依 chat id 正負選 API
- 可抽 `fn telegram_end_topic_is_delete(chat_id: i64) -> bool` 供測試

**Failure modes**

- 任一 API 失敗 → 回錯誤、不刪 session（既有順序）

**Acceptance**

- 單元：正 chat_id → delete 路徑；負 chat_id → close 路徑（mock 或 helper）
- README 寫明私聊為 delete

**In / Out**

- In: telegram adapter、spec、README
- Out: Brain／commands 解析、home 規則

## Risks / Trade-offs

- [私聊刪除不可回復] → 規格／README 明示；使用者已選此方案
- [極少數非私聊正 id] → 目前 telebrain 不當正 id 當群；可接受
