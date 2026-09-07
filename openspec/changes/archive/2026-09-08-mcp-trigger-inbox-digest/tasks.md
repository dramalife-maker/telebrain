<!--
Each task: behavior/contract + verification. File paths are locators only.
tdd: true — 先寫失敗測試再實作。
-->

## 1. 強制視窗 helper

- [x] 1.1 依 Decision「強制視窗：不受 `digest_times` 是否到期約束」與 Requirement「Operators can trigger inbox digest immediately through MCP」：實作 `force_digest_window`（名稱可微調），非 digest 時刻仍回 `[last, now]`；驗證：單元測試涵蓋 Example mid-afternoon force、無 last 時的 first-run 起點、now ≤ last 時錯誤

## 2. MCP 工具與 DI

- [x] 2.1 依 Decision「工具名與參數：`inbox_digest_run`，第一版無參數」：新增 MCP tool、列入 `TOOL_NAMES`；無 runner 時回清楚文字；驗證：tools 測試 mock／None 路徑
- [x] 2.2 依 Decision「執行路徑與排程共用 pipeline」與 Scenario「MCP force run shares scheduled pipeline behavior」：注入 runner，內部走 `run_digest_pipeline`＋與排程相同 deps；與 `run_forever` 串行；驗證：整合／單元測試證明強制跑呼叫同一 pipeline（mock 計數或同等），且 Scenario「MCP force run executes outside configured clock times」「MCP force run with no session is a no-op with clear text」通過
- [x] 2.3 依 Decision「成功才推進 last_digest_end」：`Ran` 才寫 marker；驗證：測試斷言 AnalysisFailed／Skipped 不推進、Ran 推進

## 3. 接線與回歸

- [x] 3.1 `main` 將 runner 注入 `Tools`；brain 放行名單含新工具；驗證：相關編譯／mcp 測試通過；`cargo test --lib` 含 mcp inbox 與 schedule helper 測試通過
