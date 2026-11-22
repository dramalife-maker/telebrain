## Why

`Test_Task_ExtractionFallback` 在 Go 版整套連跑時偶發失敗。五號查出根因在測試 helper：`contract-tests/batch2_helpers_test.go` 的 `commandReply` 取「快照後第一個 `sendMessage` 或 `editMessageText`」。上一個 `/task` 背景回合會先送佔位訊息「…」，約 1–4 ms 後把它改成「（沒有回應）」。下一個指令的快照若剛好落在這兩個請求之間，helper 會把上一回合的編輯當成這次的回覆。決定性證據：讓最終編輯延後 60 ms 時，原測試 5/5 失敗。Rust 版背景回合的結構相同，理論上也可能失敗。

## What Changes

- `commandReply` 改為取「快照後第一個、同一聊天與 thread 的 `sendMessage`」，不再把 `editMessageText` 當成指令回覆。
- 檢查其他以「快照後第一個請求」取值的 helper 是否有同樣的競態，一併修正。
- 調查 `Test_FailedResume_OpensFreshSessionSilently` 單次失敗（五號整套連跑 5 次中出現 1 次，單跑與加壓未重現），若與同類 helper 有關就一併修正，否則記錄觀察結果。

## Non-Goals

- 修改 Rust 或 Go 的程式行為（佔位訊息與背景回合的使用者可見行為不變）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：指令回覆的擷取不受前一回合背景編輯影響。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - Modified: contract-tests/batch2_helpers_test.go 與其他同類 helper
  - Removed: none
