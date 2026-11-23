## Why

`go-remaining-parity` 驗收時，安全審查列為 HIGH：過大文件改走 MTProto 的 fallback，在私聊與一般群組用 Bot API 的 message id 呼叫 `messages.getMessages`。這兩種聊天的 message id 是每個帳號各自編號，bot 與使用者帳號的 id 不相同，所以可能抓到使用者帳號裡另一個對話中、id 剛好相同的訊息，把無關的私人檔案下載下來交給大腦。Rust 版 `src/telegram_user/receive.rs` 的 `MtprotoDocumentFetch` 也有同樣問題，而且正在正式環境運作。

## What Changes

- Go 與 Rust 兩邊都只在頻道與超級群組使用 message id 直接抓取（`channels.getMessages`），因為這兩種聊天的 id 是共用的。
- 私聊與一般群組不再用 id 直接抓：
  - Go：改在預期的 peer 上查詢最近訊息，比對寄件人、時間、檔名與大小，比對不到就拒絕並維持失敗通知。
  - Rust：先停用這兩種聊天的 fallback，維持失敗通知。Rust 即將由 Go 取代，不移植比對邏輯。
- 下載前確認抓到的訊息屬於預期的對話（peer 相符），不相符就拒絕。

## Non-Goals

- 改變頻道、超級群組的 fallback 行為。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `telegram-document-upload`：fallback 只抓取能確認屬於同一則訊息的文件。

## Impact

- Affected specs: telegram-document-upload
- Affected code:
  - Rust（main）：`src/telegram_user/receive.rs`（`MtprotoDocumentFetch`、`oversized_fetch_peer_id`）與測試
  - Go（go-rewrite）：`services/userclient/live_source.go` 與測試
  - Removed: none
