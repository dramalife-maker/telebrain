## 1. 修正

- [x] 1.1 落實 Requirement「Command replies are captured without background-turn interference」：修改 `commandReply`，搜尋其他以快照後第一個請求取值的 helper（例如取回覆、取通知的函式），同類問題一併修正。驗證：建立一個會延後最終編輯的測試情境（例如在假 Bot API 對特定請求加延遲，或以 helper 單元測試模擬請求順序），修正前失敗、修正後通過。
- [x] 1.2 調查 `Test_FailedResume_OpensFreshSessionSilently` 的單次失敗：檢查它使用的 helper 是否有同類競態，有就修正；沒有就把調查結果寫進 `.claude/docs/problems/go-task-extraction-fallback-flaky.md`。驗證：回報結論。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] 1.1 的決定性時序測試（延後前一回合的最終編輯）對 Rust 與 Go 執行檔都通過；整套 `go test ./...` 對 Rust 與 Go（go-rewrite HEAD，`git archive` 匯出建置）各跑一次全綠，不以重複執行次數作為修正依據；gofmt／vet 乾淨；只動 `contract-tests/`；不讀寫正式 telebrain.db、只連 loopback。
