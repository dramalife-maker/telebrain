## Problem

使用者在收件匣的建議討論裡跟大腦說「略過，不記待辦」，大腦回覆好的，但該建議仍留在收件匣的建議清單中（2026-11-19 使用者回報）。

## Root Cause

MCP 只提供 `inbox_advice_propose` 與 `inbox_advice_adopt_draft` 給建議討論使用，沒有略過建議的工具；建議討論的外部參考提示（`src/brain.rs` 組的 `[外部參考：這則使用者訊息直接回覆了 Inbox 主動建議 #…]`）也沒有說明如何略過。大腦無法執行略過，只能口頭答應。

## Proposed Solution

- 新增 MCP 工具 `inbox_advice_dismiss`（`advice_id`），呼叫既有 `dismiss_advice`（`src/inbox/advice_store.rs`），效果與控制台「略過」相同（可在收件匣還原）。
  - 成功回傳 `已略過建議 #<id>，可在收件匣的「已略過」還原。`
  - 找不到回 `錯誤：找不到建議 #<id>。`；已略過、已結案或未送出回 `錯誤：建議 #<id> 目前無法略過。`
- 建議討論的外部參考提示加上：使用者明確表示略過、不處理或不用記待辦時，呼叫 `inbox_advice_dismiss`；未成功呼叫前不得回覆已略過。
- 工具清單 `TOOL_NAMES` 同步加入。

## Non-Goals

- 略過後編輯 Telegram 主場通知或移除其按鈕。
- 大腦自行判斷略過（必須是使用者明確要求）。
- 收件匣摘要候選的略過。

## Success Criteria

- 在建議討論中呼叫 `inbox_advice_dismiss` 後，該建議不再出現在 `GET /api/inbox`，且可由既有還原流程還原。
- 對不存在、已略過、已結案的建議回傳對應錯誤且不改資料。
- 外部參考提示含略過指示。
- `cargo test --lib` 新增案例通過。

## Impact

- Affected specs: inbox-advice-thread
- Affected code:
  - Modified: src/mcp/tools.rs, src/brain.rs
  - New: none
  - Removed: none
