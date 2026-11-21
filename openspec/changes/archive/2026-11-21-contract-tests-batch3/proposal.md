## Why

Go 版已補齊第二批契約測試涵蓋的斜線指令、長期記憶與重置摘要，但 Rust 版還有幾條每天會碰到的 session 行為沒有契約測試保護：重啟後被動 resume、`/agent` 切換時的摘要、新增與修改記憶時通知進行中的主聊天 session。Go 版搬這些功能前，先在 main 補上情境並在 Rust 版跑綠。

## What Changes

- 第三批契約測試，對應以下 Requirement：
  - `session-persistence`：「Sessions resume passively, not eagerly on startup」、「A failed resume falls back to opening a fresh session silently」。
  - `switch-agent`：「/agent switches the current chat or topic session to a named enabled agent」、「Invalid or missing /agent name is rejected without mutating the session」、「Successful /agent summarizes the live session then injects the stored summary」。
  - `session-reset-summary`：「Agent switch summarizes any live session key before close」、「Agent-switch rebuilt sessions receive the stored summary」。
  - `explicit-long-term-memory`：「Successful add notifies a live main-chat session when present」、「Successful update notifies a live main-chat session when present」。
- 擴充假 agent 與 harness：可設定兩個以上的 agent，假 agent 可回應 `session/resume`（成功或失敗）並記錄收到的 resume 請求，harness 可在同一份資料庫上重啟受測執行檔。

## Non-Goals

- TTL 到期摘要：`session_reset_after_hours` 最小 1 小時，黑箱測試無法等待；改由 Go 版單元測試涵蓋。
- 其他斜線指令（`/task`、`/project`、`/system`、`/close`、`/whoami`）、排程、收件匣、同步、附件、主動建議討論：之後的批次。
- 修改 Rust 程式。若發現 Rust 行為與 spec 不符，記錄並回報。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：新增第三批情境。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - New: contract-tests/ 下的第三批測試檔
  - Modified: contract-tests/ 的 harness 與假 agent、README.md
  - Removed: none
