## Why

`Test_Task_ExtractionFallback` 在 `contract-tests-helper-race` 修正後再次偶發失敗。`remove-rust-implementation` 驗證時，整套跑 4 次失敗 1 次，而且沒有保留失敗訊息。依 `.claude/docs/problems/go-task-extraction-fallback-flaky.md` 第 2 輪，必須先做出決定性重現，才能判斷錯在 Go 實作還是測試。

## What Changes

- 讓 `Test_Task_ExtractionFallback` 失敗時印出完整的請求序列：假 Bot API 收到的 sendMessage／editMessageText／forum topic 請求，以及假 agent 收到的 prompt 與時間順序。
- 以假 agent 與假 Bot API 注入延遲、控制訊息到達順序，系統性嘗試 `/task` 擷取流程中各個交界點，找出能讓測試每次都失敗的時序：擷取回應、退回路徑、topic 建立、確認回覆、背景回合。
- 找到根因後修正：
  - 根因在 Go：修 Go 實作。
  - 根因在測試或 harness：修 `contract-tests/`。
  - 兩種都要補決定性測試，修正前必紅、修正後必綠。

## Non-Goals

- 以重複執行次數作為修正依據。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：`/task` 擷取退回情境的指令回覆擷取不受時序影響。

## Impact

- Affected specs: contract-tests
- Affected code（main）: contract-tests/ 的 harness 與該測試，或 Go 的 `/task` 流程（視根因而定）
