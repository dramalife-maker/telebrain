## Why

2026-12-10 11:22 至 12-11 08:50 的 AI 用量日誌（ai-run-log）顯示：心跳 59 次佔快取讀取 1,402 萬（全部的一半以上），每次平均約 24 萬 token，因為心跳接在主對話 session 上跑、每次都重讀整段主對話；每次輸出只有一百多 token。擁有者 2026-12-11 決定心跳改成獨立的一次性執行，頻率不變。擁有者提醒一天樣本偏少，改完後持續以 ai-run-log 觀察。

## What Changes

- 每次心跳改為開一個新的短命 session（協調者的 agent 與模型、協調者的工作目錄、短命工具組），跑完即關，不再使用主對話 session。
- 回覆規則不變：`HEARTBEAT_OK` 或空回覆不送；其他內容送到主對話（home destination）。
- 心跳送出的提醒，記成一則「背景提醒紀錄」，在主對話下一次使用者訊息時一併附上，不額外跑回合；讓使用者回覆提醒時協調者知道在說什麼。
- 同一時間只跑一個心跳；上一次還沒結束時跳過。不再因主對話忙碌而跳過。

## Non-Goals

- 心跳頻率、時段、預設檢查、每日上限、清單抽屜。
- 其他背景工作的模型。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `heartbeat`：修改「Heartbeat fires on a configured interval and targets the main conversation」；移除「Heartbeat skips when the main session is busy」「Heartbeat shares and creates the main session」；新增「Heartbeat runs in its own short-lived session」「Delivered heartbeat reminders are noted to the main conversation」「Heartbeat runs do not overlap」。

## Impact

- Affected specs: heartbeat
- Affected code: services/brain/heartbeat.go（RunHeartbeat 改走短命 session）、services/heartbeat（tick）、services/scheduler/agent.go 的短命執行路徑（可共用）、services/brain（主對話下一則使用者訊息附上背景提醒紀錄）、services/mcp（心跳 run 的工具組）
- 測試：services/brain、services/heartbeat、contract-tests（心跳相關）