## Context

排程路徑已透過 `tick_inbox` → `run_digest_pipeline` 接好；MCP 僅有 `inbox_schedule_get`／`set` 與 `inbox_summary_get`。測試要等 `digest_times` 或改鐘不便。`Tools` 已有 `scheduler: Option<Arc<Scheduler>>` 供 `schedule_execute` 強制執行的先例。

## Goals / Non-Goals

**Goals:**

- MCP `inbox_digest_run` 立即跑與排程相同的 digest 管線
- 視窗不依賴「現在剛好是 HH:MM」：以 last completed → now（首次則沿用既有 first-run 起點規則）組成強制視窗
- 成功推進 `last_digest_end`；回傳精簡結果文字（period_id、outcome）
- 無有效 session 時清楚說明並 no-op（不寫 summary／確認）

**Non-Goals:**

- 改 `digest_times` 排程演算法本身
- dry-run／只分析不送確認（第一版不做）
- 自訂任意 period_start／period_end 參數（第一版無參數；需要時另開 change）
- 設定頁按鈕（可後續加，本 change 只 MCP）
- 繞過 whitelist／mention 已寫入的 JSONL 規則

## Decisions

### 工具名與參數：`inbox_digest_run`，第一版無參數

對齊既有 `inbox_*` 命名。呼叫即強制跑一輪；回傳字串含 outcome（`Ran`／`SkippedInactive`／`AnalysisFailed`）、`period_id`（若有視窗）、簡短說明。

### 強制視窗：不受 `digest_times` 是否到期約束

新增 helper（例如 `force_digest_window(now, timezone, digest_times, last_completed)`）：

- `period_end = now`（UTC）
- `period_start = last_completed`（若有且 `< period_end`）；否則用與 `due_digest_window` 相同的「前一個循環時刻」規則（依賴正規化後的 `digest_times`）
- `period_id` 格式與排程相同

若 `now` 未超過 `last_completed`（時鐘回撥等）：回傳錯誤字串、不跑管線。

替代：只在 `due_digest_window` 有值時才跑——拒絕，測不了。替代：MCP 傳任意起迄——延後。

### 執行路徑與排程共用 pipeline

MCP 觸發必須呼叫同一 `run_digest_pipeline`（同一 classifier／resolver／confirm／failure sinks），避免兩套行為。DI 比照 `schedule_execute`：`Tools` 持有可選的 `Arc<InboxDigestRunner>`（名稱可微調），`main` 注入能存取 `DigestRuntimeDeps`、settings、data_dir 的實作；測試可 `None` → 工具回「未啟用」。

併發：與 `run_forever` tick 可能同時觸發——用 `tokio::sync::Mutex`（或等同）串行化「強制＋排程」的 digest 執行，避免雙寫 summary／雙送確認。

### 成功才推進 last_digest_end

與 `tick_inbox` 一致：`Ran` 才 `save_last_digest_end(period_end)`；`AnalysisFailed`／inactive 不推進。

## Implementation Contract

**Behavior**

- 運算子（或測試 agent）呼叫 `inbox_digest_run` 後，在 session 有效時於數秒～數分鐘內完成一輪 digest（視分類耗時），主場可收到確認清單（有候選時）。
- 不必等待設定的 HH:MM。

**Interface**

- MCP：`inbox_digest_run() -> String`
- Helper：`force_digest_window(...) -> Result<DigestWindow, ...>`
- `Tools` 可選 runner；列入 `TOOL_NAMES`

**Failure modes**

- 無 runner／無 session／無設定：回傳清楚錯誤字串
- 分析失敗：回傳失敗說明；主場仍依 pipeline 通知；不推進 last end
- 與排程重入：串行，後到的等鎖

**Acceptance**

- 單元測試：`force_digest_window` 在非 digest_times 時刻仍給出 `[last, now]` 視窗
- MCP／tools 測試：有 mock runner 時回傳含 Ran／period_id；無 session 路徑回 skipped／錯誤字樣
- `cargo test` 相關 mcp／inbox 通過

**Scope**

- In：強制視窗 helper、MCP 工具、Tools DI、與 runtime 串行、測試
- Out：dry-run、自訂起迄參數、settings UI、改 catch_up／dedup

## Risks / Trade-offs

- [強制跑可能送出「不完整時段」確認清單] → 測試用途可接受；文件化於 tool description
- [分類 ACP 耗時佔用] → 與排程相同；串行避免重入雪崩
- [TOOLS 放行後 brain 也可能亂觸發] → description 寫明供運算子／測試；必要時後續加確認參數

## Migration Plan

- 部署後 MCP 清單多一工具；無需 DB migration。
- 回滾：移除工具與 runner 注入。

## Open Questions

(none)
