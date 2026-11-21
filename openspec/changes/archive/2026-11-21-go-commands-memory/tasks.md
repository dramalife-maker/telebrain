## 1. 長期記憶

- [x] 1.1 落實 Requirement「Long-term memory parity」：對照 Rust 版 `src/db/userdata.rs` 的記憶讀寫、`src/mcp/tools.rs` 的 memory 工具與 `openspec/specs/explicit-long-term-memory`，建立 `domain/memory`、`application/memory`（command／query，長度與每範圍數量上限、範圍規則，提交後發布 `memory`）、`controllers/memory`（`/api/memories`）與 MCP 四工具。驗證：application 層 table-driven 測試；記憶相關契約測試對 Go 執行檔通過。

## 2. 斜線指令

- [x] 2.1 [after: 1.1] 落實 Requirement「Slash command parity」：對照 `src/commands.rs`，在 `services/brain`（或依 go-structure 放 `application/command` 相關套件）實作管理員檢查、`/help`、`/reset`（session 重載，摘要由 3.1 補）、`/remember`。驗證：指令解析 table-driven 測試；指令相關契約測試對 Go 執行檔通過。

## 3. 注入與重置摘要

- [x] 3.1 [after: 2.1] 落實 Requirement「Session context injection parity」與「Reset summary parity」：對照 `src/brain.rs` 的開 session 注入與重置摘要流程及 `openspec/specs/session-reset-summary`，實作 briefing→記憶→摘要的依序注入（只送主場、非主聊天略過）、`/reset` 先摘要再立即開新 session、摘要回合不送 `send_message`、失敗保留舊摘要、非主聊天略過摘要；`/api/sessions`，sessions 寫入發布 `sessions`。驗證：大腦單元測試；注入與重置相關契約測試對 Go 執行檔通過。

## 4. 整體驗證

- [x] 4.1 [after: 3.1] `make test`、`make linter`、`make wire` 通過；`contract-tests/` 以 Go 執行檔連跑兩次第一批＋第二批全綠；以 Rust 執行檔跑一次仍全綠。

