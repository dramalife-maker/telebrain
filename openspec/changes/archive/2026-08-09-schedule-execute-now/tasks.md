<!--
Each task description MUST state behavior/contract + verification target.
File paths are locator context only.
-->

## 1. Scheduler 立即執行（TDD）

- [x] 1.1 先寫失敗測試：`Scheduler` 可對 active static／agent 排程立即執行一次，且 `next_run`／`status` 不變；未知 id／非 active 拒絕（design「在 `Scheduler` 新增 `execute_now(schedule_id)`，不重用 `fire` 的 advance 前綴」；requirement「Caller can force-execute an active schedule immediately without advancing lifecycle」）。驗證：scheduler 測試先紅。
- [x] 1.2 實作 `execute_now`（不呼叫 `advance`、不套用 lateness 跳過；失敗走既有通知）。驗證：1.1 測試轉綠。

## 2. MCP 工具與配線（TDD）

- [x] 2.1 先寫失敗測試：`schedule_execute` 成功／找不到／非 active；工具名在 `TOOL_NAMES` 與 permission titles（design「工具名 `schedule_execute`；回傳精簡中文結果字串」；requirement「schedule_execute is available to the resident brain」）。驗證：mcp tools 測試先紅後綠。
- [x] 2.2 實作 Tools 持有執行入口並調整 `App` 建構順序（design「Tools 持有 `Arc<Scheduler>`（或同等執行入口）以呼叫 `execute_now`」）。驗證：編譯通過；tools 測試綠；必要時 smoke／`cargo test --lib`。

## 3. 文件

- [x] 3.1 更新 README 或工具說明可見處：註明可用 `schedule_execute` 強制現在執行一次且不改 `next_run`／status。驗證：人工對照與 Non-Goals 一致。
