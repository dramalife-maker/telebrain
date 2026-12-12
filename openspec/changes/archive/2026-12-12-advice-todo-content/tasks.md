## 1. 實作

- [x] 1.1 落實「Todo added from an advice carries the advice's summary」（design「Decisions」）。驗證：情境「Advice todo uses the AI title and summary」「Empty sections are omitted」「Digest confirmation keeps the old format」，加無 AI 結果退回舊格式。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] 契約測試（`GOWORK=off`）全綠；`make build`、`make test`、`make linter` 通過；`CHANGELOG.md` Changed 一句白話（從建議加入的待辦，標題改用建議標題，內文放摘要、下一步、待釐清與原始訊息）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者從建議按「加入待辦」，待辦標題與內文排版與確認的範例一致。