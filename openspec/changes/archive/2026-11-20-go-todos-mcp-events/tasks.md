## 1. 待辦

- [x] 1.1 落實 Requirement「Todo and todo type API parity」：對照 Rust 版 `src/db/userdata.rs`、`src/settings/handlers.rs` 的待辦與類型處理及 `openspec/specs/{daily-planning,todo-record,todo-types,todo-connector-params}`，建立 `domain/todo`、`application/{todo,todotype}`（command／query／dto，含開始時間自動填入、完成時間、來源、參數合併與上限）、`controllers/todo` 與路由。驗證：application 層 table-driven 單元測試（unit_test/command、unit_test/query）；契約測試 `Test_ConsoleTodos_*` 三個對 Go 執行檔通過。

## 2. 事件

- [x] 2.1 [after: 1.1] 落實 Requirement「Server-sent events parity」：`services/events`（主題旗標、200 毫秒合併、broadcast、落後送 resync）、`controllers/events`（`/api/events`、hello、25 秒 ping、16 條上限 503）；待辦與類型的 command 在交易提交後發布 `todos`。驗證：events 單元測試涵蓋合併、上限、resync、交易失敗不發布；契約測試 `Test_Events_Stream_StartsWithHello` 通過。

## 3. MCP

- [x] 3.1 [after: 1.1, 2.1] 落實 Requirement「MCP todo tools parity」：`services/mcp`（Streamable HTTP、token 驗證、掛在同一 listener 與相同路徑，對照 Rust 版 `src/mcp/server.rs`）與七個待辦工具（對照 `src/mcp/tools.rs` 的參數、錯誤文字、確認卡格式與 Rich Markdown 跳脫）。驗證：工具單元測試；契約測試 `Test_MCPTodoTools_*` 三個與 `Test_Events_Todos_EmittedAfterMCPAdd` 對 Go 執行檔通過。

## 4. 整體驗證

- [x] 4.1 [after: 3.1] `make test`、`make linter` 通過；`contract-tests/` 以 Go 執行檔連跑兩次，回報通過清單（至少前份 4 個加本份 8 個）與仍失敗的測試；以 Rust 執行檔跑一次仍全綠。
