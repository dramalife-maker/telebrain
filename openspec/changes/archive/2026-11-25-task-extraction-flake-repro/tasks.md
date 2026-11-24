## 1. 重現與修正

- [x] 1.1 讓 `Test_Task_ExtractionFallback` 失敗時印出假 Bot API 的請求序列與假 agent 收到的 prompt，含時間順序。驗證：在測試中故意讓斷言失敗一次，確認輸出包含完整序列，之後還原。
- [x] 1.2 [after: 1.1] 落實 Requirement「Task extraction fallback is verified deterministically」：先讀 `.claude/docs/problems/go-task-extraction-fallback-flaky.md` 與 `go-fresh-session-layers-flaky.md`，再以假 agent 延遲與假 Bot API 順序控制，逐一嘗試 `/task` 擷取流程的交界點，找到能每次重現的時序；依根因修 Go 或 `contract-tests/`，並補決定性測試。調查時可以用壓力或重複執行找線索，但修正依據必須是決定性測試。驗證：決定性測試修正前必紅、修正後必綠；在回報與問題紀錄寫明根因與重現方式。

## 2. 整體驗證

- [x] 2.1 [after: 1.2] `make build`、`make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 匯出後以 go.work 建置成功；以 Go 執行檔跑契約測試第一到十一批連跑兩次全綠；`gofmt -l`、`go vet` 乾淨。
