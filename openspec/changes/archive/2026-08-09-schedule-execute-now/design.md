## Context

排程器 `Scheduler::fire` 在執行前會 `advance`（once→done、recurring 推 `next_run`）。MCP 已有 `schedule_add`／`list`／`get`／`edit`／`remove`。需求是多一個「現在強制執行一次」且**不**消耗原定到期。

`Tools` 目前沒有 `Scheduler` 參考；`App::new` 先建 tools 再建 scheduler。本 change 需讓 MCP 能呼叫排程執行入口。

## Goals / Non-Goals

**Goals:**

- MCP `schedule_execute(schedule_id)`
- 僅 `active` 可執行
- 執行語意對齊排程觸發（static／agent、Schedule 權限、通知路徑、不建 run、不 resume session）
- 不呼叫 `advance`：不改 `next_run`／status
- 短 tool 回傳

**Non-Goals:**

- slash `/schedule run`
- 對 done／cancelled 排程重跑
- 改 `max_lateness`／poll 行為
- 讓手動執行走 Ask 或可插話
- 在 tool result 回傳完整 agent 輸出

## Decisions

### 在 `Scheduler` 新增 `execute_now(schedule_id)`，不重用 `fire` 的 advance 前綴

`execute_now`：載入排程列；非 active 或找不到 → 回錯誤；否則依 kind 走既有 `report(prompt)` 或 `run_agent`，失敗走 `report_failure`。明確**不**呼叫 `advance`，也**不**套用 lateness 跳過（手動就是現在跑）。

替代方案：把 `next_run` 改成 now 再等 tick。捨棄原因：會消耗到期、once 變 done，與已確認假設相反。

### Tools 持有 `Arc<Scheduler>`（或同等執行入口）以呼叫 `execute_now`

調整 `App::new` 建構順序：先建 `Scheduler`，再 `Tools::new(..., scheduler)`。測試可注入假 scheduler 或直接測 `Scheduler::execute_now`。

替代方案：mpsc 佇列。捨棄原因：多一層非同步、錯誤回傳難同步給 tool。

### 工具名 `schedule_execute`；回傳精簡中文結果字串

成功：`已執行排程 #<id>（<title>）。`（或等價）。失敗：找不到／非 active／執行錯誤摘要。不把 static／agent 全文塞進回傳值。

## Implementation Contract

**Behavior**

- 大腦呼叫 `schedule_execute` 且 id 指向 active 排程時，telebrain 立即依該排程 kind 執行一次，並把結果／失敗送到綁定聊天；DB 上該列的 `next_run` 與 `status` 不變。
- 非 active 或未知 id → tool 回錯誤，不執行。

**Interface / data shape**

- MCP：`schedule_execute` + `schedule_id: i64`
- `TOOL_NAMES` 含此名；大腦白名單自動涵蓋
- `Scheduler::execute_now(id) -> Result<(), Error>`（或等價，供 tools 轉成字串）

**Failure modes**

- 未知 id／非 active → 錯誤字串，無副作用
- 執行中 agent／送訊失敗 → 既有 `report_failure` 通知使用者；tool 亦可回短錯誤；**仍不** advance

**Acceptance criteria**

- Scheduler 單元測試：execute_now 跑 static／agent 路徑且 status／next_run 不變；非 active 拒絕
- MCP tools 測試：成功／找不到／非 active
- `cargo test` 相關模組通過

**Scope boundaries**

- In：execute_now、MCP tool、白名單、建構順序、測試、必要 README 一句
- Out：slash、done 重跑、advance、Ask 模式、完整輸出進 tool result

## Risks / Trade-offs

- [手動執行可能與即將到期的 tick 幾乎同時跑兩次] → 可接受；語意就是多跑一次
- [Tools 依賴 Scheduler 增加耦合] → 單一 Arc 依賴，勝於複製執行邏輯
- [agent 執行可能超過 MCP tool 預設耐心] → tool 可在 spawn 後先回「已開始」或同步等待；本 change 採**同步等待**與排程器 fire 一致，並在 design 註明若過慢再另案改 async 回報

## Migration Plan

- 無 schema 變更
- 回滾：移除 tool 與 execute_now 即可

## Open Questions

- （無）假設已確認
