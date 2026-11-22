## 1. 替換點

- [x] 1.1 落實 Requirement「Inbox test feed override」的設定部分：在啟動時讀取並驗證 `TELEBRAIN_INBOX_TEST_FEED_URL`（比照 `TELEBRAIN_TELEGRAM_API_URL` 的寫法與錯誤訊息），使用時記一次只含 host 的警告；收件匣啟用判斷在 feed 模式下不要求 session 檔與 API 憑證，但仍要求 `user_client_configured`。驗證：Rust 單元測試涵蓋未設定、合法 URL、非 http(s) 值、feed 模式下無 session 仍啟用、`user_client_configured` 為假時不啟用。
- [x] 1.2 [after: 1.1] 落實同一 Requirement 的收訊部分：feed 模式下以長輪詢取代 MTProto 收訊，協定（路徑、offset、JSON 欄位）由實作決定並寫在 `contract-tests/README.md`，欄位與 `ObservedMessage` 一一對應；取得的訊息走既有的 `map_observed_to_record`、白名單、mention 閘門與 append；最近對話清單與過大文件改走 MTProto 的路徑回報 user client 不可用；接上既有的關閉流程。驗證：Rust 測試以本機假 feed 驗證訊息寫入、非白名單被丟棄、操作者身分影響 mention 判定、關閉時迴圈結束。

## 2. 整體驗證

- [x] 2.1 [after: 1.2] `cargo test`、`cargo clippy` 無新增警告；契約測試第一到七批以 Rust 執行檔連跑兩次全綠；未設定變數時正式收訊路徑的既有測試不變；確認變數不出現在設定頁、API 回應與資料庫。
