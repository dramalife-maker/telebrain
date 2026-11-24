## Why

收件匣的資料來源是 Telegram 使用者帳號（MTProto）。Go 版還沒有 MTProto 用戶端，收件匣的擷取、摘要、主動建議都無法運作。Rust 版用 grammers，Go 版需要等價的用戶端、登入流程與長駐收訊。這部分不依賴收件匣契約測試（契約測試會以測試 feed 取代 MTProto），可以先做。

## What Changes

- 採用 `github.com/gotd/td` 作為 Go 版 MTProto 用戶端。
- 設定頁的使用者帳號登入 API：`/settings/api/user-client/status`、`start`、`code`、`password`，路徑、JSON 形狀、狀態碼與文字比照 Rust 版 `src/settings/handlers.rs`；成功後保存可重開的 session 與 `api_id`／`api_hash`，狀態回應不含 session 內容與 `api_hash`。
- session 存放於資料目錄的獨立檔案（gotd 格式），與 Rust 的 grammers session 不相容：切換到 Go 版時要重新登入一次。
- 長駐收訊：有效 session 且憑證齊全才啟動；把 Update 轉成與 Rust `ObservedMessage` 相同欄位的觀測訊息，交給可替換的下游介面（收件匣寫入在之後的 Go 收件匣規格接上）；idle stall 重連、重試預算、超過預算時停用收件匣並經 bot 通知主場一次、設定頁標示需重新登入；接上共用關閉流程。
- 最近對話清單（設定頁白名單用）。

## Non-Goals

- 收件匣的寫入、摘要、候選、主動建議、確認（等 `contract-tests-batch8` 後的 Go 收件匣規格）。
- 測試 feed 替換點的 Go 版（協定由 Rust 的 `inbox-test-feed-hook` 定義，隨 Go 收件匣規格一起做）。
- 過大文件改走 MTProto 下載（隨收件匣一起）。
- 轉換 Rust 的 grammers session。

## Capabilities

### New Capabilities

- `go-user-client`：Go 版 Telegram 使用者帳號的登入、session 保存與長駐收訊。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-user-client（新）
- Affected code（go-rewrite 分支）:
  - New: services/userclient/（gotd 用戶端、登入、收訊、觀測訊息映射）、controllers/userclient/、測試
  - Modified: cmd/server/（生命週期）、cmd/server/wire.go、go.mod、`.gitignore`（session 檔）、AGENTS.md
  - Removed: none
