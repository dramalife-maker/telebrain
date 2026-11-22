## 1. 測試 feed 與擷取

- [x] 1.1 確認 `contract-tests-batch8` 已在 main commit；在 go-rewrite 執行 `git merge main`。落實 Requirement「Inbox test feed parity」：照 `contract-tests/README.md`「收件匣測試 feed」一節的協定，對照 Rust 版 `src/telegram_user/receive.rs` 與 `src/main.rs` 中 `TELEBRAIN_INBOX_TEST_FEED_URL` 的處理，feed 模式取代 `go-user-client` 的 MTProto 收訊來源，產出相同的觀測訊息。驗證：環境變數驗證的 table-driven 測試（未設定、合法、非 http(s)）；feed 模式下沒有 session 仍啟用、`user_client_configured` 為假時不啟用；以本機假 feed 測試訊息到達下游。
- [x] 1.2 [after: 1.1] 落實 Requirement「Inbox capture parity」：對照 Rust 版 `src/inbox/`（record、whitelist、mention、store、capture、names）與 `src/chat/telegram.rs` 的 FYR 前綴，實作觀測訊息轉紀錄、白名單（含顯示名稱）、mention 閘門、每聊天 JSONL、名稱、媒體 metadata、冪等，以及白名單的設定 API 部分。驗證：映射與閘門的 table-driven 測試；第八批 `inbox-capture`、`inbox-whitelist-labels`、`forward-fyr-label` 契約測試對 Go 執行檔通過。
- [x] 1.3 [after: 1.2] 落實 Requirement「JSONL writes do not lose records」：依 `docs/design/go-inbox-db.md` 第 3 節實作 per-path 鎖、tmp + `Sync` + `Rename` 的 prune、用完即關的 append、檔尾換行修補與壞行跳過；prune 的「已處理」判定查 DB（此時 `inbox_candidates` 仍是舊 schema）。驗證：以決定性方式測試 append 與 prune 交錯（例如以 hook 讓 prune 停在寫入 tmp 之後再 append）不遺失紀錄；半行檔案的 append 與讀取測試。

## 2. 整體驗證

- [x] 2.1 [after: 1.3] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到七批與第八批擷取部分以 Go 執行檔連跑兩次全綠（第八批 digest 與 API 屬 `go-inbox-candidates`，除外），且 `contract-tests/` 無修改；未設定 feed 時 `go-user-client` 的收訊路徑不受影響。
