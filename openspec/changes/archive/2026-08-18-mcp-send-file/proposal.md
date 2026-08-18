## Why

機器人現在只能 `send_message` 傳文字。worker 在專案裡產出的報告、圖、壓縮檔無法送到 Telegram，使用者還是得自己去開資料夾。

## What Changes

- 新增 MCP 工具 `send_file(chat_id, thread_id, path, caption?)`
- 仍走既有記憶體 relay，不在工具裡打 Telegram
- 路徑必須是已存在的檔，且在已註冊專案目錄內；超過 Bot 檔案上限（50MB）拒絕
- 同一回合可同時有最後一次 `send_message` 與多個 `send_file`
- 只送檔、沒送文字，不算沒有回應
- Telegram 用 `sendDocument`；排程 agent 有送檔也算成功產出
- 摘要回合若排入檔案 relay，一樣丟棄

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `agent-reply-channel`: `send_file` 與 `send_message` 並列為送出路徑；relay 帶檔案清單
- `chat-allowlist`: 出站 `send_file` 同樣不重驗 allowlist
- `session-reset-summary`: 摘要回合誤送的檔案 relay 一併丟棄

## Impact

- Affected specs: `agent-reply-channel`, `chat-allowlist`, `session-reset-summary`
- Affected code:
  - New: （無獨立 crate）
  - Modified: `src/mcp/tools.rs`, `src/mcp/relay.rs`, `src/mcp/server.rs`, `src/chat/mod.rs`, `src/chat/telegram.rs`, `src/brain.rs`, `src/scheduler.rs`
  - Removed: （無）
