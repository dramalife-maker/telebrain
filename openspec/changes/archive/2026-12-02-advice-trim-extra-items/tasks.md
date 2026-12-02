## 1. 實作

- [x] 1.1 落實 Requirement「Extra facts and questions are trimmed instead of failing the batch」：在解析分析結果後、`Validate` 之前把 `facts`、`questions` 截到 `MaxArrayItems`，並在呼叫端（有 batch id 的地方）記 `slog.Warn`（batch、欄位、原本項數；不含內容）；`Validate` 的項數檢查可保留作為防線。提示詞補上「facts 與 questions 各最多 5 項」。重新評估（reeval）共用同一個解析路徑的話一併適用。驗證：單元測試涵蓋 6 項 facts 被截成 5 項且建議照常產生、6 項 questions 同樣處理、截完仍超過總字數上限時照舊失敗、警告內容不含項目文字；提示詞測試斷言含上限說明；調整 `advice_analysis_test.go` 原本期待「facts 超過 5 項上限」錯誤的案例。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試一輪全綠（`GOWORK=off`）。
