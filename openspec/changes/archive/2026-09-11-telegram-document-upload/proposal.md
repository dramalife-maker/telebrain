## Why

Telegram agent bot（`ChatAdapter` for Telegram，`src/chat/telegram.rs`）目前在 `handle_message` 一律丟棄沒有 `text()` 的訊息（含 document），使用者傳檔案給 bot 時 agent 完全看不到。使用者需要能把檔案交給 agent（例如請它讀一份文件），但不需要 bot 自動解析檔案內容——只需要 agent 知道「這裡有一份檔案，路徑在哪」，後續由 agent 自行決定要不要開啟。

## What Changes

- 新增：agent bot 收到帶 `document` 附件的 Telegram 訊息時不再丟棄，會走完整白名單（chat / sender / thread）檢查後放行。
- 新增：白名單通過後，下載該 document 存到目前 session 對應 cwd 下的 `.brain/temp/` 資料夾，檔名為 `<message_id>_<原始檔名>`。
- 新增：送進 agent 的 prompt 文字最前面加一行提示 `[使用者上傳了檔案：.brain\temp\<message_id>_<原始檔名>]`（相對 cwd 路徑），與現有 `tag(msg)` 一樣位於文字最前段；若訊息本身有 caption 文字則接續在提示之後。不解析檔案內容。
- 新增：下載失敗時（Bot API 錯誤、磁碟寫入錯誤等）不中止整輪 prompt，改為降級提示 `[附件下載失敗，agent 看不到這份檔案]`，並記錄 warning log。
- 不支援：photo 訊息（貼圖／圖片）維持現有行為，一律丟棄。
- 不支援：不額外限制檔案大小（沿用 Telegram Bot API 對 bot 下載檔案原生的 20MB 上限），不做 `.brain/temp` 清理／過期機制。

## Capabilities

### New Capabilities

- `telegram-document-upload`：Telegram agent bot 接收使用者上傳 document、白名單放行、下載存檔、以及把附件路徑提示注入 agent prompt 的行為契約。

### Modified Capabilities

(none)

## Impact

- Affected code:
  - Modified: src/chat/telegram.rs
  - Modified: src/chat/mod.rs
  - Modified: src/brain.rs
