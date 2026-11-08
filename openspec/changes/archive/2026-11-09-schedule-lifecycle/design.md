## Context

`schedules` 表的 `status` 只允許 `active` 與 `done`（CHECK 條件）。排程器每輪呼叫 `Store::due_schedules`（`status = 'active' AND next_run <= now`），對每筆執行 `Scheduler::fire`：先 `advance`（一次性轉 `done`、週期性寫下一次 `next_run`），晚太久就通知「錯過了…這次跳過」，否則送出靜態內容或執行 agent；錯誤由 `report_failure` 通知聊天。`execute_now` 是手動執行，不改生命週期。

大腦的 `schedule_remove` 呼叫 `cancel_schedule`，把狀態設成 `done`。設定頁 API 有 `GET /api/schedules`（可依 `status` 篩選）、`GET/PUT /api/schedules/{id}`；PUT 拒絕非 `active` 的排程。行事曆 API 與總覽週列用 `list_all_schedules` 展開 `active` 排程的觸發日期。

`schedule-management` 規格目前寫明「沒有暫停狀態」與「觸發不持久化執行紀錄」，本變更要修改這兩條。

`schedules.project_id` 以外鍵參照 `projects`；其他資料表沒有參照 `schedules`。

## Goals / Non-Goals

**Goals:**

- 可以暫停、恢復、刪除排程
- 看得到每個排程上次何時執行、結果、失敗原因
- 大腦與網頁看到一致的狀態

**Non-Goals:**

- 前端排程頁（`console-schedules`）
- 網頁一句話新增排程（`schedule-nl-create`）
- 完整執行歷史；只保留最近一次
- 不改通知聊天的既有行為

## Decisions

### 暫停以 paused_at 欄位表示

新增 `paused_at TEXT`（UTC，NULL 表示未暫停）。`status` 仍只有 `active`、`done`，暫停中的排程是 `status = 'active' AND paused_at IS NOT NULL`。

替代方案：在 `status` 加 `paused`。要重建 `schedules` 資料表（SQLite 不能改 CHECK），還有外鍵與索引要處理；加欄位只需 `ensure_column`，風險低很多。

### 暫停中的排程不觸發也不顯示在行事曆

`due_schedules` 加上 `paused_at IS NULL`。行事曆 API 與總覽週列只展開未暫停的 `active` 排程。暫停時保留 `next_run` 不變，僅作顯示參考。

### 恢復時不補跑

恢復時清掉 `paused_at`，並以 `next_after` 從現在往後算下一次寫入 `next_run`。一次性排程若算不出未來時間（原定時間已過），恢復失敗並回「這個一次性排程的時間已過，請先修改時間」，狀態不變。

### 上次執行紀錄

新增 `last_run_at TEXT`（UTC）、`last_result TEXT`（`ok`、`failed`、`skipped`，NULL 表示從未執行）、`last_error TEXT`。

| 情況 | `last_result` | `last_error` |
|---|---|---|
| 靜態排程送出、agent 執行成功 | `ok` | 清空 |
| agent 執行錯誤或逾時 | `failed` | 錯誤摘要（同通知內容，截到 500 字） |
| 晚太久被略過 | `skipped` | 清空 |
| 手動執行 | 依結果記 `ok` 或 `failed` | 同上 |

通知聊天的行為不變；紀錄寫入失敗只記 log，不影響通知與下一次排程。

### 篩選條件

`GET /api/schedules?status=` 支援：

| 值 | 條件 |
|---|---|
| `active` | 進行中且未暫停 |
| `paused` | 進行中且已暫停 |
| `failed` | 進行中、未暫停且 `last_result = 'failed'` |
| `done` | 已結束 |
| 省略或 `all` | 全部 |

### 刪除是真的刪除

`DELETE /api/schedules/{id}` 從資料庫移除該列，回 200；不存在回 404。不論狀態都可刪除。大腦的 `schedule_remove` 維持標成已結束，不新增刪除工具。

### 暫停與恢復的接口

`POST /api/schedules/{id}/pause`、`POST /api/schedules/{id}/resume`。對已結束的排程回 400；已是目標狀態回 200 且不變。MCP 新增 `schedule_pause`、`schedule_resume`，行為相同，工具名稱加入 `src/mcp/tools.rs` 的工具清單。

`PUT /api/schedules/{id}` 允許編輯暫停中的排程；編輯不會自動恢復。`execute_now` 允許手動執行暫停中的排程並記錄結果，不改暫停狀態。

## Implementation Contract

**介面**

```json
GET /api/schedules/{id} → { ..., "paused_at": "2026-11-08 15:00:00" | null,
  "last_run_at": "2026-11-08 07:00:00" | null, "last_result": "ok" | "failed" | "skipped" | null,
  "last_error": "..." | null }
POST /api/schedules/{id}/pause   → 200 { "ok": true }
POST /api/schedules/{id}/resume  → 200 { "ok": true, "next_run": "..." } | 400 { "ok": false, "error": "這個一次性排程的時間已過，請先修改時間" }
DELETE /api/schedules/{id}       → 200 { "ok": true } | 404
```

**驗收**

- `cargo fmt --check`、完整 `cargo test`、`cargo clippy --all-targets`、`node scripts/test-control-panel.cjs`
- migration 測試：舊表套用後新增 4 個欄位、資料不變，重跑不出錯
- 排程器測試：暫停中不觸發；恢復後 `next_run` 在現在之後；四種結果的紀錄
- 真實驗收：重啟後 `/api/schedules` 回傳新欄位，排程照常觸發；只建立標題含 `[驗收測試]` 的排程做暫停、恢復、刪除，驗完刪除，不改使用者既有排程

**範圍**

- 包含：上述資料、排程器、API、MCP 工具與測試。
- 不包含：Non-Goals。

## Risks / Trade-offs

- [正式資料庫新增欄位] → `ensure_column` 可重複執行；重啟前備份 `telebrain.db`
- [錯誤摘要可能含敏感資訊] → 與聊天通知內容相同，不額外暴露；截斷 500 字
- [暫停的一次性排程永遠不會觸發] → 恢復時要求先改時間，清單上顯示暫停狀態
- [`status=failed` 與暫停重疊] → 暫停優先，不列入 failed
