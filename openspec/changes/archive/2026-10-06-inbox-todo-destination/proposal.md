## Why

Inbox 確認清單的「加入待辦」目前只能寫進內建 mytodo。使用者實際常用的待辦工具各不相同（Notion、自建系統），telebrain 需要讓使用者把確認後的項目寫到自己的工具，而不是再手動搬運。

## What Changes

- 新增 `TodoSink` 抽象：輸入 inbox 紀錄與內容模板，輸出不透明的 `ref`（URL 或字串）。第一版實作 `mytodo`（預設）與 `mcp-agent`。
- `mcp-agent` 每次開一個獨立、一次性的 ACP session（Bypass 模式），只掛使用者設定的目的地 MCP server；prompt 要求 agent 先以 inbox record id 標記搜尋既有項目，不存在才建立，並回傳 `{ref}`。沒有 `ref`、逾時（預設 60 秒）或 agent 出錯一律視為失敗。
- 目的地設定為全域單一一份：目的地類型、MCP server（HTTP URL 與 Bearer token）、使用者自訂指示。auth token 在 settings 頁以 `SECRET_MASK` 遮罩，不回顯。
- `confirm_add` 改為先呼叫 sink、成功取得 `ref` 後才標記 `captured`；失敗時不標記、確認訊息的按鈕保留，並以 alert 提示失敗與「可能已建立，請先檢查」。
- 確認訊息的成功回饋改用 `ref`（不再是 `todo_id: i64`）；mytodo 仍以其編號作為 `ref`。
- **BREAKING**：`confirm_add` 簽章與 `InboxActionResult::Added` 的 `todo_id: i64` 改為不透明 `ref`。

## Non-Goals

- 不做 webhook sink（之後再評估）。
- 目的地 MCP 第一版只支援 HTTP URL 加 Bearer token（與現有 `mcp_payload` 一致）；不支援 stdio command 與 OAuth。
- 不做 per-chat 或 per-來源 的目的地覆寫；全域單一目的地。
- 不做按鈕時選目的地（多目的地同時顯示）。
- 不限制目的地 MCP 內的工具種類：一次性 session 使用 Bypass，安全前提是 inbox 只收白名單 chat；白名單放寬時需重新評估。
- 失敗時不自動退回 mytodo。

## Capabilities

### New Capabilities

- `inbox-todo-destination`: 可配置的待辦目的地、`TodoSink` 契約、mcp-agent 一次性 session 的行為（防重複標記、`ref` 回傳、逾時與失敗判定）、目的地設定與機密遮罩。

### Modified Capabilities

- `inbox-digest`: 確認「加入」的行為由「寫 mytodo 並標 captured」改為「寫入已設定的目的地、成功取得 ref 後才標 captured」，失敗時保留按鈕；成功回饋文字使用 `ref`。

## Impact

- `src/inbox/confirm.rs`：`confirm_add` 順序與簽章、內容模板加入 record id 標記。
- 新增 `src/inbox/sink.rs`（`TodoSink`、mytodo 實作、mcp-agent 實作），沿用 `src/inbox/classifier.rs` 的一次性 session 模式。
- `src/main.rs`：inbox callback handler 改走 sink，`InboxActionResult::Added` 帶 `ref`。
- `src/chat/telegram.rs`：成功狀態按鈕與 toast 文字使用 `ref`。
- `src/db/schema.sql`、`src/db/settings.rs`、`src/config.rs`、`src/settings/handlers.rs`、`src/settings/page.html`：目的地設定欄位與 token 遮罩。
- `src/agents/base.rs`：`McpServerRef` 目前只描述 telebrain 自身 MCP，需能表達使用者設定的目的地 server。
