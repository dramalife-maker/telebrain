## Why

Bot API `getFile` 對超過約 20MB 的 document 回 `file is too big`。topic／主對話都會中招，agent 只看到「附件下載失敗」。本機已有登入的 grammers user client，MTProto 可以下大檔，但下載路徑沒接上。

## What Changes

- Bot API 因檔案過大失敗時，改用目前收訊迴圈那顆 user-client `Client`，依 `chat_id`／`message_id` 把同一則 document 寫進既有的 `.brain/temp` 路徑
- 成功時 agent 收到與小檔相同的上傳提示，並寫入 `doc_downloads`
- 無 user-client session、收訊未就緒、或 MTProto 也失敗：維持既有失敗提示，不中止該輪 prompt
- 不開第二個 grammers session（同一 session 檔不能雙開）

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `telegram-document-upload`: Bot API 因檔案過大失敗後，在 user client 可用時改走 MTProto 下載；成功與失敗提示語意不變
- `mtproto-receive`: 收訊迴圈把活著的 `Client` 公開給大檔下載，結束時收回；不得另開 session

## Impact

- Affected specs: `telegram-document-upload`、`mtproto-receive`
- Affected code:
  - New: （無必要新 crate；fallback 掛在既有 telegram_user 與 brain）
  - Modified: `src/brain.rs`、`src/telegram_user/receive.rs`、`src/telegram_user/mod.rs`、`src/chat/telegram.rs`、`src/main.rs`
  - Removed: （無）
