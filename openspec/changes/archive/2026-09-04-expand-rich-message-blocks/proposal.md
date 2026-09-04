## Why

`format=richMessage` 目前只支援 `table`，無法送出 Telegram Bot API 已提供的折疊區塊（`details`、`expandable_blockquote`）與其他文字／結構 block。使用者需要用 rich message 呈現結構化、可折疊的內容，而不只是表格。

## What Changes

- 擴充 `InputRichBlock`：接齊本階段範圍內的文字／結構 block（含 `details`、`expandable_blockquote`）。
- 引入可巢狀的 `RichText` 序列化型別，取代表格儲存格等欄位上的純字串限制。
- 更新 brain briefing／MCP `send_message` 說明，讓 agent 知道可用的 block 與 JSON 形狀。
- 既有 `table` JSON（含 `cells`、純字串 cell text）維持可反序列化。

## Capabilities

### New Capabilities

- `rich-message-blocks`: Telegram `sendRichMessage` 文字／結構 block 與 RichText 的送出契約（含折疊區塊）。

### Modified Capabilities

(none)

## Impact

- Affected specs: `rich-message-blocks`（新）
- Affected code:
  - Modified: `src/chat/rich_message.rs`, `src/brain.rs`, `src/mcp/tools.rs`, `src/scheduler.rs`
  - Related: `src/chat/telegram.rs`, `src/chat/mod.rs`（送出路徑沿用既有 `MessageFormat::RichMessage`）
