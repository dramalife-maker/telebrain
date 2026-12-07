## Why

擁有者 2026-12-07 回報排程的 bug：排程的聊天是家用群組（`chat.group_id`），話題是 0 或空白，而設定裡有主場話題（`chat.home_thread_id` > 0）時，訊息會送到群組的 General，而不是主場話題。這需要防呆。

## What Changes

- 排程與 followup 執行時，若同時符合以下三個條件，送訊息、agent session key、傳檔都改用主場話題：
  - 目的地是家用群組。
  - 話題為空或為 0。
  - 有設定主場話題。
- 在執行當下依目前設定判斷，所以既有的排程、AI 用 `schedule_add` 帶 thread 0 建立的排程都能涵蓋。
- 建立或編輯排程時，thread 0 一律存成沒有話題。
- 其他聊天、或明確指定非 0 話題的排程不受影響。

## Non-Goals

- 回頭修改既有排程資料（執行時判斷即可）。
- 改變主聊天的分類規則。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `schedule-management`：新增「Schedules to the home group fall back to the home thread」。

## Impact

- Affected specs: schedule-management
- Affected code:
  - 排程執行：services/scheduler（scheduler.go 的 sendTo、agent.go、followup.go）
  - 建立與編輯排程：application/schedule（建立／編輯時正規化 thread 0）、services/mcp（schedule_add）
- 測試與文件：contract-tests、CHANGELOG.md
