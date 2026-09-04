## Why

`format=richMessage` 目前強制 `text` 為 `InputRichBlock` JSON 陣列，agent 必須手寫巢狀 schema（heading.size、list.items.blocks 等）才能用 table／details。Telegram Bot API 的 `InputRichMessage` 本就支援三選一：`markdown`、`html`、或 `blocks`。允許以 Rich Markdown 字串送出，可大幅降低 agent 產物成本，同時保留既有 blocks 路徑。

## What Changes

- `format=richMessage` 時依 `text`（trim 後）自動選擇送出路徑：以 `[` 開頭 → 解析為 `blocks`；否則 → 放入 `InputRichMessage.markdown`
- 以 `[` 開頭但 JSON／block 反序列化失敗時硬失敗（不改成 markdown）
- 更新 brain briefing、`send_message` 工具說明、scheduler prompt：只引導 Rich Markdown（不教 JSON blocks）
- 既有 blocks JSON 呼叫行為不變（runtime 仍支援；文件不推）

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `rich-message-blocks`: `richMessage` 的 `text` 可為 Rich Markdown 字串或既有 `InputRichBlock` JSON 陣列；定義偵測規則與硬失敗邊界
- `agent-reply-channel`: `ChatAdapter`／Telegram 實作對 `richMessage` 的送出路徑改為可依內容選擇 `blocks` 或 `markdown` 欄位（format allowlist 不變）

## Impact

- Affected specs: `rich-message-blocks`, `agent-reply-channel`
- Affected code:
  - Modified: `src/chat/rich_message.rs`, `src/chat/telegram.rs`, `src/chat/mod.rs`, `src/brain.rs`, `src/mcp/tools.rs`, `src/scheduler.rs`
