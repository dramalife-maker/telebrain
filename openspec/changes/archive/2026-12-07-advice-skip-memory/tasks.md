## 1. 實作

- [x] 1.1 落實「Initial analysis knows recently skipped Advice」（design「Decisions」）：`ListRecentlyDismissed`、`BuildAdvicePrompt` 的略過區塊、分析服務帶入清單。驗證：repository 測試（暫存 DB，24 小時邊界、上限、排序）、domain 測試涵蓋「Skipped Advice is listed for the next analysis」「Duplicate of a skipped Advice is rejected」「No skipped Advice adds no block」、服務測試確認清單帶入分析。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] 契約測試（`GOWORK=off`）全綠；`CHANGELOG.md` Fixed 一句白話（例：略過的建議，對方接著同一件事再傳時不會又建一張卡，除非有新要求或狀況改變）；`make build`、`make test`、`make linter` 通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者略過一則建議後，對方延續同一件事的訊息不再產生重複的建議。（擁有者已驗收 2026-12-07）