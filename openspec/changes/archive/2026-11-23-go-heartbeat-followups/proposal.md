## Why

`contract-tests-batch10` 中，心跳與非同步追蹤的測試在 Go 版失敗：Go 只搬了心跳設定欄位，沒有心跳執行、`heartbeat_*` 工具、`followup_*` 工具與到期執行，主控台的 `/api/followups` 也不存在。另有 7 個心跳測試在 Go 版「空轉通過」：它們斷言什麼都沒發生，而 Go 根本沒有心跳。

## What Changes

- 心跳（`heartbeat` 全部）：
  - 依間隔觸發並送主對話；遵守活躍時段；`HEARTBEAT.md` 閘門與內容；主 session 忙碌時略過；共用並建立主 session；
  - `HEARTBEAT_OK` 不轉送；不送佔位訊息；失敗只記日誌。
  - 背景計時器與 `TELEBRAIN_TEST_TICK_TRIGGERS` 的心跳路由呼叫同一函式，路徑與回應照 `contract-tests/README.md`。
- 心跳清單工具：`heartbeat_list`、`heartbeat_add`、`heartbeat_remove`，預設 briefing 說明何時使用（`heartbeat-checklist-tools` 全部）。
- 非同步追蹤（`async-mcp-followup` 全部）：
  - 與排程分開儲存，使用 `go-schedules` 重建後的 `followups` 表；
  - `followup_add`／`followup_list`／`followup_complete`／`followup_cancel`；
  - 到期時開短命 agent 執行；未完成就重排，到上限放棄；完成後只把最終結果通知常駐大腦。
  - 到期認領比照排程，用條件式 UPDATE，不重複執行。
- `/api/followups`：比照 Rust 版 `src/settings/handlers.rs`。
- 第十批 7 個在 Go 空轉通過的心跳測試，列為「實作後仍須綠」，驗收時以真的觸發 tick 確認。

## Non-Goals

- 每日規劃、主控台月曆等其他第十一批範圍。

## Capabilities

### New Capabilities

- `go-heartbeat-followups`：Go 版心跳、心跳清單工具與非同步追蹤需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-heartbeat-followups（新）
- Affected code（go-rewrite 分支）:
  - New: services/heartbeat、services/followup、對應 MCP 工具、controllers/followup 與測試
  - Modified: routers（tick 觸發路由、/api/followups）、services/brain（主 session 忙碌判斷、briefing）、cmd/server（生命週期）、cmd/server/wire.go
  - Removed: none
