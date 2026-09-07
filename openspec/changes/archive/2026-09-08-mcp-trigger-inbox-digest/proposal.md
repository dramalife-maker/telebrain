## Why

排程 digest 只在設定時刻觸發，測試時要等到 12:30／20:00 或改系統時間很不方便。需要一個 MCP 工具可立即跑同一條 digest 管線，方便驗證 capture→分析→summary→確認清單。

## What Changes

- 新增 MCP 工具 `inbox_digest_run`：呼叫後立即執行與排程相同的 digest 管線（讀視窗 JSONL、補名、分析、summary、主場確認）
- 強制視窗以「上次成功 `period_end`（或首次視窗規則）→ 現在」為準，**不**要求當下必須落在 `digest_times` 時刻
- 成功 `Ran` 時推進 `last_digest_end`；無 session／分析失敗回傳清楚文字（MCP 慣例不拋例外）
- 工具列入 `TOOL_NAMES`／brain 放行名單（與其他 inbox MCP 一致）

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-digest`: 新增「運算子可經 MCP 立即觸發一次 digest」需求與場景

## Impact

- Affected specs: `inbox-digest`
- Affected code:
  - Modified: `src/mcp/tools.rs`, `src/inbox/runtime.rs` 與／或 `src/inbox/schedule.rs`（強制視窗輔助）, `src/main.rs`（若 Tools 需注入 pipeline deps）
  - New: （可選）小型 helper 模組若強制視窗邏輯需單測隔離
  - Removed: (none)
