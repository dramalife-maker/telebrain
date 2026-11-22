## Why

收件匣是 Go 版最後一大塊未搬的功能，但收件匣的資料來源是 MTProto 使用者帳號（grammers），契約測試無法以假服務驅動：自製假 MTProto 伺服器要實作加密協定，成本過高。Rust 的收訊流程已有乾淨的切面：`telegram_user/receive.rs` 先把 Update 轉成 `ObservedMessage`，之後才經 `map_observed_to_record`、白名單、mention 閘門寫入收件匣。比照 `TELEBRAIN_TELEGRAM_API_URL`，在這個切面加一個測試替換點，契約測試就能從 `ObservedMessage` 開始驅動整條收件匣流程（擷取、摘要、候選、主動建議、確認）。

## What Changes

- 新環境變數 `TELEBRAIN_INBOX_TEST_FEED_URL`：設定且非空時，收件匣收訊不連 MTProto，改向該 URL 長輪詢取得 `ObservedMessage` 序列與操作者身分，之後沿用既有的映射、白名單、mention 閘門與寫入流程。
- 使用 feed 時，收件匣視為已啟用，不需要 user-client session 檔與 API 憑證（`user_client_configured` 仍須為真）。
- 只接受 `http`／`https` URL，其他值讓啟動失敗並指名該變數；使用時啟動記一次警告（只含 host）；不經設定頁或 API 暴露、不寫入資料庫；未設定時行為完全不變。
- 使用 feed 時，其他需要 user client 的功能（最近對話清單、過大文件改走 MTProto）回報不可用，不嘗試連線。
- 新增 `contract-test-hooks` 的 Requirement 記錄這個替換點。

## Non-Goals

- 收件匣契約測試本身（下一份 `contract-tests-batch8`）。
- Go 版的對應替換點（隨 Go 收件匣規格一起做）。
- 改變正式環境的收訊行為。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-test-hooks`：新增收件匣測試 feed 替換點。

## Impact

- Affected specs: contract-test-hooks
- Affected code（main 分支，Rust）:
  - Modified: `src/telegram_user/receive.rs`、`src/inbox/gate.rs`（或收訊啟動處）、`src/main.rs`（環境變數讀取與驗證）、相關測試
  - Removed: none
