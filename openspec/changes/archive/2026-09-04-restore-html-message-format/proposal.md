## Why

列表、多段說明等內容用 Telegram HTML 子集通常比 MarkdownV2 好讀、也好寫。先前從 agent 可見的 format allowlist／briefing 拿掉 `html` 後，MCP `send_message` 會直接拒收，即使底層 `MessageFormat::Html` 與 Telegram `ParseMode::Html` 仍可用。

## What Changes

- 將 `html` 加回 MCP `ALLOWED_FORMATS`，使 `send_message(format="html")` 可通過驗證。
- 更新 brain briefing、`send_message` 工具說明、scheduler prompt，重新列出 `html` 並簡述適用情境。
- 調整／翻轉「briefing 不應列出 html」等測試，改為斷言 html 在允許清單中。
- 對齊 `agent-reply-channel`：允許的 format 為 `plain`／`markdown`／`html`／`richMessage`（補上現行已有的 `richMessage`，並恢復 `html`）。

## Non-Goals

- 不改 Telegram HTML 子集或自動 escape／sanitize。
- 不實作新的 parse mode；不改 `ChatAdapter` 送出路徑（已支援 Html）。
- 不擴充 `richMessage` block（屬 `expand-rich-message-blocks`）。
- 一般對話失敗時不新增 html→plain 自動降級（scheduler 既有降級維持不動）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `agent-reply-channel`: 回復 `html` 為允許的 `send_message` format，並將 `richMessage` 納入規範化的 format 清單。

## Impact

- Affected specs: `agent-reply-channel`
- Affected code:
  - Modified: `src/mcp/relay.rs`, `src/mcp/tools.rs`, `src/brain.rs`, `src/scheduler.rs`

