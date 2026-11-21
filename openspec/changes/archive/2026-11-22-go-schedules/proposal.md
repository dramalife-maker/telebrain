## Why

`contract-tests-batch5`（main a10f87d）在 Rust 版全綠，Go 版 6 個全部失敗：Go 版沒有排程 MCP 工具、`/api/schedules` 與排程器。排程是每天自動執行的功能，Go 版要取代 Rust 版必須補齊。

## What Changes

- 排程資料：`schedules` 表的讀寫（application／domain／repository），欄位、驗證與生命週期比照 Rust 版 `src/db/`、`src/scheduler.rs`。
- 下次執行時間：週期與單次規則的計算、單次到期、規則預覽。
- MCP 工具：`schedule_add`、`schedule_list`、`schedule_get`、`schedule_edit`、`schedule_remove`、`schedule_pause`、`schedule_resume`、`schedule_execute`，參數、摘要文字與錯誤文字比照 Rust 版 `src/mcp/tools.rs`。
- HTTP API：`/api/schedules`（列表與狀態篩選、建立）、`/api/schedules/preview`、`/api/schedules/{id}`（取得、編輯、刪除）、`/api/schedules/{id}/pause`、`/api/schedules/{id}/resume`，比照 Rust 版 `src/settings/handlers.rs`。
- 排程器背景任務：依 `poll_interval_seconds` 輪詢；靜態排程原文送出、agent 排程經目錄 agent 執行，不保存 run 紀錄與可恢復 session；失敗經聊天回報；記錄執行結果；`schedule_execute` 立即執行且不推進生命週期。
- 寫入後發布對應事件主題。
- DBA 審查建議併入：
  - 共用的「改名舊表重建」helper：在執行器交易內運作、拒絕重建被參照的表、保留 AUTOINCREMENT 高水位、提交前 `foreign_key_check`（交易內無法關閉外鍵，見 DBA 第二次審查）；重建 `schedules`、`followups`、`doc_downloads`：AUTOINCREMENT、INTEGER 識別欄位、`+08:00` 時間與 CHECK。
  - 到期排程先以條件式 UPDATE 認領再執行，不重複觸發。
  - `audit_log` 保留最近 10000 筆。

## Non-Goals

- `/api/schedules/draft`（一句話產生草稿，依賴 agent 擷取，契約測試未涵蓋）。
- 每日規劃、排程範本、主動建議等以排程器驅動的其他功能。

## Capabilities

### New Capabilities

- `go-schedules`：Go 版排程資料、MCP 工具、HTTP API 與排程器需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-schedules（新）
- Affected code（go-rewrite 分支）:
  - New: domain／application／controllers 的 schedule、services/scheduler、MCP 排程工具、必要的 migration 與測試
  - Modified: services/mcp/、routers/、cmd/server/（背景任務生命週期）、cmd/server/wire.go
  - Removed: none
