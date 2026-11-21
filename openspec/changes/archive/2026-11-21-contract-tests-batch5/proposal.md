## Why

排程是 telebrain 每天自動執行的功能（每日規劃、提醒、agent 定時任務），Rust 版沒有契約測試保護。Go 版搬排程前，先在 main 補上情境並在 Rust 版跑綠。收件匣依賴 MTProto 使用者帳號，假服務成本較高，另開一批。

## What Changes

- 第五批契約測試，對應 `schedule-management` 的 Requirement：
  - 「Schedule record fields and validation」、「Shared schedule creation validation」
  - 「Recurring schedule next-run computation」、「One-time schedule next-run computation and expiry」
  - 「Static schedule triggers send prompt content verbatim」、「Agent schedule triggers execute via the catalog agent」
  - 「Schedule triggers do not persist run records or resumable sessions」、「Schedule trigger failures are reported via chat, not silently persisted」
  - 「Schedule lifecycle status transitions」、「Schedule pause and resume」、「Schedule run outcome is recorded」、「Schedule deletion and status filters」
  - 「Schedule summaries include the prompt content」、「Caller can fetch one schedule by id」
  - 「Caller can force-execute an active schedule immediately without advancing lifecycle」、「schedule_execute is available to the resident brain」
  - 「Schedule rule preview」
- 觸發行為優先以 `schedule_execute` 立即執行來驗證；依時間自動觸發的情境只在單一測試能於 90 秒內完成時納入（可調整 `poll_interval_seconds`），否則記錄並略過。
- 擴充 harness：呼叫排程 MCP 工具與 HTTP API 的輔助、斷言假 Bot API 收到的排程訊息。

## Non-Goals

- 「Schedule draft from a sentence」、「Panel edits the schedule rule and kind」（依賴 agent 擷取與控制台 UI）。
- `schedule-console`、`schedule-templates`、`daily-planning`（之後的批次）。
- 收件匣、同步、附件、主動建議討論。
- 修改 Rust 程式。若發現 Rust 行為與 spec 不符，記錄並回報。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：新增第五批情境。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - New: contract-tests/ 下的第五批測試檔
  - Modified: contract-tests/ 的 harness、README.md
  - Removed: none
