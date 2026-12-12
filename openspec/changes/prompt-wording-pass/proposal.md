## Why

收件匣、排程草稿與排程觸發的 prompt 有幾處讓模型或維護的人多花力氣：收件匣的英文 prompt 混用 operator 和 owner 兩個詞，略過清單的規則是中文，update 規則在單則和群組重新評估各寫一份；排程草稿沒說一次性的時間要放哪個欄位，也沒要求 agent 指令要能在沒有對話時看懂；排程觸發的 prompt 把 code fence 規則講兩次，也沒說第一行和長度。擁有者 2026-12-12 選了這三項。

## What Changes

- 收件匣分析、重新評估、群組重新評估、`<OWNER>` 區塊與重新評估輸入一律用 owner；略過清單的規則改成英文；update 欄位規則抽成共用的 `updateFieldsRule`。
- 排程草稿 prompt 說明重複排程 `is_recurring` 為 true、`cron` 填五欄式，一次性排程 `is_recurring` 為 false、`cron` 填本地時間 `YYYY-MM-DD HH:MM`，並各給一個輸出範例；要求 agent 指令寫成不靠這段對話也懂的完整指令。
- 排程觸發 prompt 的 code fence 規則合成一句，加上「第 1 行直接講結論、整則盡量短，排程指令另外指定格式時照指令」。

## Non-Goals

- 不改收件匣的判斷規則、JSON 格式或驗證；討論附註維持中文。
- 不改排程草稿的欄位、驗證與 API。
- 不改排程觸發的送出方式與權限處理。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `schedule-management`：新增「Schedule draft prompt explains one-time times and standalone instructions」「Scheduled run prompt states its format once」。

## Impact

- Affected specs: schedule-management
- Affected code: domain/inbox（advice_analysis.go、advice_reeval.go、advice_group.go、advice_owner.go、advice_snapshot.go）、domain/scheduledraft/scheduledraft.go、services/scheduler/agent.go
- 測試：domain/inbox、domain/scheduledraft、services/scheduler
