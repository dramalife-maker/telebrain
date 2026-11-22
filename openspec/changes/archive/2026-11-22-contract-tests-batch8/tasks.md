## 1. harness 擴充

- [x] 1.1 為 Requirement「Eighth scenario batch for inbox capture, digest and API」擴充 harness：先讀 proposal 列出的五個 capability spec、`contract-tests/README.md` 中 `TELEBRAIN_INBOX_TEST_FEED_URL` 的 feed 協定，以及 Rust 版 `src/inbox/`（capture、store、digest、pipeline、classifier、confirm、candidates）與 `src/settings/handlers.rs` 的 `/api/inbox*`；實作假 feed 伺服器（只綁 loopback，可依腳本控制訊息順序與操作者身分）、啟用收件匣的設定輔助、讀取收件匣 JSONL 與摘要的輔助，假 agent 可依腳本回應分類器與摘要請求。驗證：harness 單元測試涵蓋假 feed 與新輔助；預期轉綠的測試為新增的 harness 單元測試。

## 2. 第八批情境

- [x] 2.1 [after: 1.1] 擷取：`inbox-capture`（白名單、mention 閘門、JSONL 進出、名稱、媒體 metadata、白名單 API、根目錄、feed 驅動、冪等；保留期限能決定性驗證才納入）、`inbox-whitelist-labels`、`forward-fyr-label`。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 2.1] 摘要：`inbox-digest` 的各 Requirement，以 MCP 立即觸發為主，確認回呼經假 Bot API 驅動；分類器嚴格解析以假 agent 回應格式錯誤的答案驗證。驗證：新測試對 Rust 執行檔通過。
- [x] 2.3 [after: 2.2] API：`inbox-http-api` 全部（候選持久化、共用動作、建議時間欄位、列表、動作）。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.3] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一到八批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次（go-rewrite HEAD，`git archive` 匯出建置，`GOWORK=off`，不碰 telebrain-go worktree），回報第八批在 Go 版失敗的清單（預期幾乎全部）；確認未讀寫正式 telebrain.db 與正式 `.brain/`、只連 loopback；README 更新（含略過的情境）。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。
