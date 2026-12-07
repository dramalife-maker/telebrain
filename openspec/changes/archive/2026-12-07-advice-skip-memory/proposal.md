## Why

擁有者 2026-12-07 回報：略過一則主動建議後，對方接著同一件事再傳訊息，下一則主動建議又把同一個議題列一次。原因是初次分析只拿到未結案建議清單（`ListOpenSuggestions` 排除 `dismissed_at`），看不到擁有者剛略過的建議。

## What Changes

- 初次分析的 prompt 另附「擁有者近 24 小時略過的建議」清單（不受信任的參考資料，最多 10 筆）。
- 指示分析：新訊息若只是延續已略過的同一件事、沒有新要求或狀況改變，決定 `skip`；有新要求或狀況改變才 `suggest`。
- `duplicate_of` 仍只能指向未結案建議，不能指向已略過的。

## Non-Goals

- 略過後暫停整個話題（擁有者選 A，不做 B／C）。
- 改變略過按鈕或畫面。
- 重新評估（re-evaluation）流程。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-proactive-advice`：新增「Initial analysis knows recently skipped Advice」。

## Impact

- Affected specs: inbox-proactive-advice
- Affected code:
  - 查詢：database/repository/inbox_advice.go（新增近 24 小時略過清單）、domain/inbox/advice_repository.go
  - Prompt：domain/inbox/advice_analysis.go（`BuildAdvicePrompt` 多一個區塊）
  - 服務：services/inbox/advice.go、advice_agent.go（把清單帶進分析）
- 測試與文件：contract-tests、CHANGELOG.md