## Problem

`inbox-todo-destination` 的 requirement「mcp_agent sink runs an isolated one-shot session mounting only the destination MCP」寫明 title 只要「包含」`@<server>/` 就屬於目的地。實作（commit c21c4fe）已改為只在 title 開頭比對（可有一個 `Running: ` 前綴），且前綴後的第一個以空白分隔的 token 必須非空並只含 `[A-Za-z0-9_-]`。spec 與實作不一致。

## Root Cause

權限閘的 title 比對規則在實作中收緊後，spec 尚未同步。

## Proposed Solution

修改該 requirement 的「title 屬於目的地」定義為開頭錨定加工具名 token 規則，並新增一個 scenario 與一個 Example 表格，列出被拒絕與放行的 title。

## Non-Goals

- 不修改任何應用程式碼；實作已在 c21c4fe。
- 不規範權限被拒絕時的 log 內容。
- 不改為比對結構化的工具名稱；目前 agent 傳來的權限請求只有 `kind` 與 `title`。

## Success Criteria

- 主 spec 的 title 定義不再提 contains，並描述開頭錨定與工具名 token 規則。
- 新 scenario 對應 `src/inbox/sink.rs` 的測試 `權限閘要求_title_以目的地前綴開頭且有工具名`。
- `spectra validate inbox-sink-gate-title-anchor` 通過。

## Impact

- Affected specs: `inbox-todo-destination`（MODIFIED 一個 requirement）
- Affected code:
  - Modified: none
  - New: none
  - Removed: none
