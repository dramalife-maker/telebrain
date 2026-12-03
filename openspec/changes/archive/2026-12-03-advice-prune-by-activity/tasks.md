## 1. 實作

- [x] 1.1 落實 Requirement「Bounded retries and expiry」的保留期與活動更新：`database/repository/inbox_advice.go` 的 `Prune` 條件改為 `updated_at <= stamp(cutoff)`（cutoff 以 `stamp()` 格式化，不直接傳 `time.Time`）；`RecordDiscussionMessage` 改為單一交易——插入討論訊息，真的新增一列時以同一個 `stamp(now)` 執行 `UPDATE inbox_advice_batches SET updated_at = ? WHERE id = ?`，不加狀態條件；重複訊息不更新。驗證：repository 測試（暫存資料庫）涵蓋情境「Recent discussion keeps an old advice」「Idle advice is pruned by last update」「Duplicate message does not refresh」，以及新增訊息後 `updated_at` 等於訊息的 `created_at`；既有清理與來源一起刪除的測試仍通過。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter` 通過；`gofmt -l`、`go vet` 乾淨；`CHANGELOG.md` 的 Unreleased 記一筆 Changed（主動建議改為最後活動滿 30 天才清理）。
