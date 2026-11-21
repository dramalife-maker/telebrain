## Why

`contract-tests-batch6` 發現 spec 與 Rust 不一致：`task-project-routing`「An agent removed or disabled before resume falls back to the brain's default agent」要求停用的 agent 在 resume 時靜默退回預設 agent，但 Rust 版只有「已移除」會退回，「已停用」會回聊天「處理這則訊息時出錯：agent "a2" 已停用」。這段 spec 寫於 Python 版時期。

核對結果：
- 已停用：Rust 回錯誤且不開 session，契約測試照此斷言，Go 一致。spec 改照 Rust。
- 已移除：Rust 只在紀錄的 agent 剛好是大腦預設 agent 時退回，其他情況回錯誤（`src/brain.rs` 1452–1482）。Go 版的 `sessions.agent` 外鍵為 `ON DELETE SET NULL`，agent 被移除後紀錄變 NULL，改用預設 agent，符合 spec 原意。保留 spec 的「退回預設」，Rust 的差異記為已知、不修（Rust 即將由 Go 取代）。

## What Changes

- 修改該 Requirement：已停用的 agent 回錯誤、不開 session；已移除的 agent 退回預設 agent 且不回錯誤（維持原意）。

## Non-Goals

- 修改 Rust 或 Go 的行為。
- 為「已移除」補契約測試：Rust 與 spec 不一致，契約測試無法在 Rust 版跑綠；改由 Go 單元測試涵蓋。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `task-project-routing`：停用 agent 在 resume 時的行為改為回錯誤。

## Impact

- Affected specs: task-project-routing
- Affected code: none
