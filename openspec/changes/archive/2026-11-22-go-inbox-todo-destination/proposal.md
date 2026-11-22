## Why

`go-inbox-candidates` 的候選加入待辦只接了 mytodo。`contract-tests-batch9` 的 `Test_Inbox_TodoDestination_MytodoMarker`、`_McpAgent` 在 Go 版失敗：沒有記錄 id 標記、沒有 `mcp_agent` 目的地。這是 `docs/design/go-inbox-db.md` 拆分的第 3 份，主動建議會用到它。

## What Changes

- 待辦目的地為全域單一設定，預設 mytodo；設定頁的 Bearer token 遮罩比照 Rust 版。
- sink 回傳不透明的參照；失敗時紀錄維持未處理。
- 待辦內容帶記錄 id 標記。
- `mcp_agent` sink：以只掛載目的地 MCP 的一次性隔離 session 執行，失敗條件比照 Rust 版。
- `docs/design/go-inbox-db.md` 第 5 節的規則：
  - mytodo 去重：先查同來源的待辦，已存在就回傳既有 id。
  - `mcp_agent` 以 `id:` 標記做冪等。
  - 寫入 `last_error`、`audit_log`、log 前過濾 token。
  - 目的地從 `mcp_agent` 切回 mytodo 時清空 `inbox_todo_mcp_*`。
  - 掛載 MCP 時 token 放 header 或 env，不放命令列。

## Non-Goals

- 主動建議的「Telegram 加入待辦」按鈕（`go-inbox-advice`）。
- 備份檔權限與保留份數（DB 待辦）。

## Capabilities

### New Capabilities

- `go-inbox-todo-destination`：Go 版收件匣待辦目的地需與 Rust 版一致，並採用 DBA 審查的冪等與機密規則。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-inbox-todo-destination（新）
- Affected code（go-rewrite 分支）:
  - New: services/inbox 的 sink（mytodo、mcp_agent）與測試
  - Modified: application/inbox（候選加入待辦改用 sink 介面）、application/settings（目的地設定、遮罩、切換清 token）、services/agent（一次性隔離 session）、cmd/server/wire.go
  - Removed: none
