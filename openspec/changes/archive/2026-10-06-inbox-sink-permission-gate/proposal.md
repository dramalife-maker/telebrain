## Problem

`inbox-todo-destination` 的 requirement「mcp_agent sink runs an isolated one-shot session mounting only the destination MCP」寫明一次性 session 為 bypass 模式，也沒有規範權限判斷與 prompt 內容的不可信標記。實作（commit cbf3008）已改為 Auto 模式加權限閘，並以分隔標記包住 inbox 內容，spec 與實作不一致。

## Root Cause

Bypass 模式的 agent 不會發出權限請求，原 spec 的「權限一律放行」沒有任何一道實際的限制；補強在實作先行，spec 尚未同步。

## Proposed Solution

修改該 requirement 並新增 scenario：

- session 為 Auto 模式。
- 權限閘只放行 kind 為 `other` 且 title 屬於目的地 MCP server 的工具呼叫（`mcp__<server>__<tool>`，server 名稱中不屬於 `[A-Za-z0-9_-]` 的字元以 `_` 取代；或 `@<server>/<tool>`）；其餘請求一律拒絕；server 名稱為空時一律拒絕。
- prompt 以 `<<<INBOX_ITEM_BEGIN>>>` 與 `<<<INBOX_ITEM_END>>>` 包住 inbox 內容並標明為不可信資料；內容中若含這兩個標記，先移除。

## Non-Goals

- 不修改任何應用程式碼；實作已在 cbf3008。
- 不限制目的地 MCP 內的工具種類（含修改、刪除類）。
- 不規範 Auto 模式下各 agent 對例行讀寫工具是否攔截。

## Success Criteria

- 主 spec 中該 requirement 不再提 bypass，並含權限閘與不可信標記的 scenario。
- 每個新 scenario 都對應 `src/inbox/sink.rs` 既有測試。
- `spectra validate inbox-sink-permission-gate` 通過。

## Impact

- Affected specs: `inbox-todo-destination`（MODIFIED 一個 requirement）
- Affected code:
  - Modified: none
  - New: none
  - Removed: none
