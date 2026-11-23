## 1. Rust（main）

- [x] 1.1 落實 Requirement「Fallback only fetches a document proven to be the same message」的 Rust 部分：`MtprotoDocumentFetch` 只在頻道／超級群組以 id 抓取，私聊與一般群組直接回錯誤（維持失敗通知），下載前確認訊息的 peer 與預期相符。驗證：Rust 單元測試涵蓋私聊與一般群組不抓取、超級群組抓取、peer 不符拒絕；`cargo fmt --check`、`cargo clippy` 無新增警告；`cargo test` 全過；契約測試對 Rust 跑一次全綠。

## 2. Go（go-rewrite）

- [x] 2.1 落實同一 Requirement 的 Go 部分：`services/userclient/live_source.go` 頻道／超級群組以 `channels.getMessages` 抓取；私聊與一般群組在預期 peer 上查最近訊息，依寄件人、時間、檔名、大小比對，比對不到就拒絕；下載前確認 peer 相符。驗證：單元測試涵蓋 id 撞號時不下載無關訊息、比對成功下載、比對失敗拒絕、超級群組以 id 抓取、peer 不符拒絕；每項做變異檢查；契約測試第一到十一批連跑兩次全綠；`make test`、`make linter`、`make wire`、`gofmt -l`、`go vet` 乾淨。
