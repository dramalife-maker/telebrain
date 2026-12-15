## Why

心跳目前各項檢查各自提醒（快到期、積壓、卡住、預告），一天下來是好幾則零散的訊息，沒有人幫使用者判斷「今天先做哪幾件」。擁有者 2026-12-12 決定加一個每日簡報：每天早上一次，系統整理事實，由 agent 挑出今天最需要使用者處理的事，回覆編號就能直接處理。

## What Changes

- 心跳設定加開關 `check_briefing`（預設關）。
- 打開後，每天 08:00 起的第一次心跳，系統先整理事實：逾期、7 天內到期與進行中的待辦，還沒處理的收件匣建議，待確認的收件匣請求（每個聊天／話題只給件數，不給內容），追蹤中的 followup，今天的排程；每件附編號（`T-`、`A-`、`F-`）與上次被心跳提過的日期。
- agent 依固定格式挑出最多 3 件，每件寫「編號｜事情｜為什麼是今天｜建議下一步」，最後列今天的排程；這則一定送出，不回 `HEARTBEAT_OK`。
- 同一天只送一次；同一輪其他檢查的發現一起記為已提過。打開簡報時不另外送行事曆預告。
- `heartbeat_notices.kind` 加 `briefing`。

## Non-Goals

- 不改其他檢查的門檻、每日上限、清單抽屜、心跳執行方式。
- 不讀收件匣請求的原文或建議摘要。
- 不新增 agent 可用的工具；處理仍靠使用者回覆編號，由主對話照現有方式處理。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `heartbeat`：新增「Heartbeat daily briefing」；修改「Heartbeat defaults and settings section」（五個開關）。

## Impact

- Affected specs: heartbeat
- Affected code: domain/settings（設定鍵）、domain/heartbeat（briefing.go、preset.go、prompt.go、notice.go）、services/heartbeat、database/repository/heartbeat_source.go、cmd/rdbms/migrate（1797100000）、views（設定勾選）、scripts/test-views.cjs
- 測試：domain/heartbeat、services/heartbeat、database/repository、cmd/rdbms/migrate、domain/settings
