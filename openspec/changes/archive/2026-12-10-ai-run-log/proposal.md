## Why

擁有者 2026-12-10 把協調者 agent 改用 sonnet 後，擔心背景工作（建議分析、摘要分類、心跳等）消耗大量 token。背景工作都用協調者 agent 的模型，但目前日誌只有 ACP 程序啟動時的 `spawning ACP agent`，沒有工作種類、模型、耗時，已開著的 session 上的回合也不記，無法估算用量。擁有者選擇先記錄、觀察一週，再決定是否把背景工作改用較便宜的模型。

## What Changes

- 每一次送給 AI 的回合（一次性回合與既有 session 上的回合）完成後，在日檔寫一行 Info 日誌 `msg="ai run"`，帶工作種類、agent、模型、耗時、成功與否；backend 有回報 token 用量時一併記錄。
- 每個呼叫點指定固定的工作種類代碼。

## Non-Goals

- 控制台畫面或統計 API。
- 改變任何工作使用的模型或頻率。
- 記錄提示或回覆內容。

## Capabilities

### New Capabilities

- `ai-run-log`：AI 回合的用量日誌。

### Modified Capabilities

(none)

## Impact

- Affected specs: ai-run-log（新）
- Affected code: services/agent（isolated.go、session 的 Prompt 包裝）、services/agent/acp 與 codex backend（token 用量，若有）、各呼叫點（services/inbox、services/brain、services/scheduler、services/coworker、application/scheduledraft、services/todosync）
- 測試：services/agent 單元測試、各呼叫點的種類代碼測試