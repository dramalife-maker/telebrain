## 1. 實作

- [x] 1.1 落實 Requirement「Read-only option source names are matched by whole words」：改 `domain/todosync` 的唯讀判定（前綴後須接分隔字元或大寫，名稱拆詞後不含寫入動詞，`destructiveHint` 不是 true；`readOnlyHint` true 照舊）。驗證：單元測試用表格涵蓋規格範例所有名稱，以及 `readOnlyHint` true、`destructiveHint` true 兩種標註；預期轉綠：`getAndDelete`、`fetch_and_archive`、`listings` 不再呼叫。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter` 通過；`make contract-test` 全綠；`spectra validate connector-options-readonly-tighten`。
