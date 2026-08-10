## Context

`/task` 會 `open_thread` + `open_thread_session`；`ChatAdapter::close_thread`（Telegram `closeForumTopic`）與 `Store::delete_session` 已存在，但沒有 slash 把它們串起來。關閉後若只關 Telegram、不刪 `sessions` 列，之後在同一 topic 說話仍可能 resume 舊 ACP session。

## Goals / Non-Goals

**Goals:**

- Admin 在 topic 內下 `/close`：Telegram 關閉該 topic，並刪除對應 `sessions` 列與記憶體 slot
- General／home 不可關；忙碌先 cancel 再關（對齊 `/reset` 的 cancel 節奏，但不重開 session）
- 刪列後同一 topic 再有活動 → 全新 session（無舊 `acp_session_id` resume）

**Non-Goals:**

- 不呼叫 `deleteForumTopic`（硬刪 topic）
- 不實作 `/reopen` slash；Telegram 端手動 reopen 後由既有被動開 session 路徑處理
- `/close` 不做 `summarize_before_close`（與 `/reset` 不同）
- 不新增 MCP tool 關閉 topic
- 不改變非 admin 的 slash 閘門

## Decisions

### `/close` 無參數，只關目前訊息所在 topic

與 `/reset`／`/agent` 一樣讀 `msg.thread_id`。缺 `thread_id`（General）→ usage／錯誤字串，不打 API。

替代：`/close <id>` — 拒絕，YAGNI，且易誤關。

### 拒絕關閉 home thread

若 `msg.conversation_id == group_id` 且 `thread_id` 等於設定的 home（`home_thread_id` 字串，或未設定時的 `None` 主線已在上一條擋），回錯誤、不關。實作對齊 `ChatConfig::is_main_chat`／hello home 判定。

### 關閉順序：cancel（若忙）→ Telegram close → close_slot → delete_session

1. 忙碌：cancel 進行中輪次（同 `reload_session` 的 try_lock／cancel）
2. `chat.close_thread(chat_id, thread_id)`
3. `Brain` 收掉 slot（`close_slot`）
4. `store.delete_session(chat_id, Some(thread_id))`

Telegram 失敗則中止後續、回錯誤，避免「本機已刪但 Telegram 仍開」。本機 delete 失敗則 log／回錯誤（Telegram 可能已關）。

不在 `close_slot` 內隱式 `delete_session`（`/reset` 等路徑不刪列）；`/close` 明確多一步刪列。

### 解析落在 `commands::take_close`，dispatch 在 `App`

與 `take_task` 同型：`Take::Ok(())`／`Usage`／`NotMatched`。handler 需要 `Config` 的 home 判定與 `chat`／`brain`／`store`，放 `main.rs` 的 `close_topic`（名稱對齊 `open_task_topic`）。

## Implementation Contract

**Behavior**

- Admin 在非 home 的 topic 內送 `/close` → 該 topic 在 Telegram 關閉；`sessions` 無該列；記憶體 registry 無該 key；回覆確認字串
- 之後同一 `(chat_id, thread_id)` 再來訊息 → 被動開新 session（無舊 ACP resume）
- General、home、非 admin：不關 topic、不刪列

**Interface**

- `commands::take_close(text) -> Take<()>`
- `CLOSE_USAGE` 常數
- `Brain` 新增明確關閉 API（例如 `close_thread_session(chat_id, thread_id)`）：cancel-if-busy → `close_slot`；`delete_session` 可由 App 呼叫或由此 API 一併做——實作選「Brain 方法內含 delete」，讓測試只打 Brain／假 chat

**Failure modes**

| 情況 | 行為 |
| --- | --- |
| 無 thread_id | 回 usage／錯誤，不打 Telegram |
| home thread | 回錯誤，不打 Telegram |
| `close_thread` 失敗 | 回錯誤，不 delete_session |
| `delete_session` 失敗 | 回錯誤（Telegram 可能已關） |

**Acceptance**

- 單元：`take_close` 解析；拒絕 General／home；成功路徑呼叫 close_thread + delete_session 且 registry 清空
- `cargo test --lib` 相關模組通過

**In scope / Out of scope**

- In: slash、Telegram close、slot、sessions 刪列、README 一行用法
- Out: deleteForumTopic、reopen slash、close 時摘要、MCP

## Risks / Trade-offs

- [Telegram 已關、delete_session 失敗] → 回錯誤並 log；下次訊息仍可能誤 resume；可接受，手動再清或重試 `/close` 可能因 topic 已關而再失敗——實作時若 `close_thread` 回「已關閉」類錯誤，仍繼續刪列（若 API 可辨）。若無法辨，記錄為已知限制。
- [使用者手動 reopen 已關 topic] → 預期：新 session；無額外處理。
