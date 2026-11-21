## 1. 收訊與允許名單

- [x] 1.1 落實 Requirement「Telegram intake and allowlist parity」：對照 Rust 版 `src/chat/telegram.rs` 的收訊與允許名單判斷及 `openspec/specs/chat-allowlist`，在 `services/telegram` 加入分派與允許名單過濾。驗證：table-driven 單元測試涵蓋 chat、使用者、話題的允許與拒絕；契約測試 `Test_Telegram_Allowlist_IgnoresDisallowedSenders` 對 Go 執行檔通過。

## 2. Agent 與大腦

- [x] 2.1 [after: 1.1] 落實 Requirement「Agent session and brain round trip parity」的 agent 部分：對照 `src/agents/acp.rs`、`src/agents/profiles/claude_code.rs`，建立 `services/agent`（ACP stdio 客戶端、`claude-code` profile、帶入 MCP server、逾時與行程清理）與 `application/session`（sessions 表讀寫）。驗證：以 `contract-tests` 的假 agent 或同等替身做單元測試，涵蓋 initialize、session/new、session/prompt 與 session 持久化。
- [x] 2.2 [after: 2.1] 落實同一 Requirement 的大腦部分：對照 `src/brain.rs` 的 briefing、訊息前綴、relay 與佔位訊息處理，建立 `services/brain`；`services/mcp` 新增 `send_message`（對照 `src/mcp/tools.rs` 與 `src/mcp/relay.rs`）。驗證：大腦單元測試涵蓋前綴格式與 relay 送出；契約測試 `Test_Telegram_RoundTrip_AllowedUser` 對 Go 執行檔通過。

## 3. setup 模式資料 API

- [x] 3.1 落實 Requirement「Setup mode data API unavailability parity」：對照 Rust 版 `src/settings/handlers.rs` 在服務未就緒時回 503 的 handler，Go 版在 setup 模式讓待辦、類型等資料 API 回相同的 503 與錯誤形狀，不讀寫資料；契約測試 `Test_ConsoleTodos_UnavailableInSetupMode` 在 main 工作目錄的 `contract-tests/` 新增（交 pm2 在 main commit 後再 merge）。驗證：該契約測試對 Rust 與 Go 執行檔都通過。

## 4. 整體驗證

- [x] 4.1 [after: 2.2, 3.1] `make test`、`make linter` 通過；`contract-tests/` 以 Go 執行檔連跑兩次，回報通過清單與仍失敗的測試；以 Rust 執行檔跑一次仍全綠。
