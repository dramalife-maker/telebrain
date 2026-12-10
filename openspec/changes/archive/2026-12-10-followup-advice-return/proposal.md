## Why

擁有者 2026-12-10 回報兩件事：
1. 在收件匣建議的討論裡建立的 followup，完成結果送到主對話（協調者），不會回到原本那張建議的討論；擁有者希望結果直接回到原本的建議討論。
2. followup 的回覆文字很擠：短命 agent 的 briefing 沒有要求 richMessage 格式，而沒有排隊回覆時，結果摘要以純文字送出（services/scheduler/followup.go:241-245）。

## What Changes

- 從建議討論建立的 followup 記住來源建議；完成後，結果交給那張建議的討論 session（靜默回合），並記入該建議的討論串；建議已不存在時退回主對話。
- followup 的短命 agent briefing 要求 `send_message` 用 `format=richMessage`，`result_summary` 用條列與分段撰寫。
- 系統直接送出的 followup 結果（沒有排隊回覆時）改用 richMessage，被拒絕時退回純文字。

## Non-Goals

- 改變 followup 的輪詢頻率、次數或刪除規則。
- 從主對話建立的 followup 行為（仍回主對話）。
- 收緊建議討論的工具範圍。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `async-mcp-followup`：新增「Followups created in an advice discussion report back to that discussion」與「Followup output is formatted as rich messages」。

## Impact

- Affected specs: async-mcp-followup
- Affected code: cmd/rdbms/migrate（followups 加 advice_id 欄位）、database/repository/followup.go、domain/followup、services/mcp（runs.go 的 Run 帶建議 id、followup_tools.go Add）、services/brain（advice.go、followup.go 交付）、services/scheduler/followup.go（briefing 與結果送出格式）、services/inbox（記入討論串）
- 測試：repository（暫存 DB）、services/mcp、services/brain、services/scheduler、contract-tests