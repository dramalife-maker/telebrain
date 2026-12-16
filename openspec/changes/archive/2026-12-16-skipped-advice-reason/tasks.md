## 1. 略過清單帶原因

- [x] 1.1 落實修改後的「Initial analysis knows recently skipped Advice」：`ListRecentlyDismissed` 讀最新一次略過的原因，`OpenSuggestion.Reason`。驗證：`Test_ListRecentlyDismissed_CarriesTheReason`。
- [x] 1.2 [after: 1.1] 略過區塊每列標原因、說明分三種原因寫規則。驗證：`Test_BuildAdvicePrompt_SkippedSuggestionsCarryTheirReason`、`Test_BuildAdvicePrompt_ListsSkippedSuggestions`。

## 2. 文件與整體驗證

- [x] 2.1 [after: 1.2] `CHANGELOG.md` Changed 一句白話。
- [x] 2.2 [after: 2.1] `make test`、`make linter`、契約測試（`GOWORK=off`）在擁有者機器上全綠。
