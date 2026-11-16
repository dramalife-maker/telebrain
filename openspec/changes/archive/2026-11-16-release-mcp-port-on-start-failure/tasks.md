## 1. 啟動失敗釋放 MCP port

- [x] 1.1 符合「Setup mode on invalid config or port conflict」：`App::run`（`src/main.rs`）在 MCP server task 啟動後、回傳 `RunEnd` 前的任何錯誤返回（MCP 就緒探測、`chat.start`、`chat.preflight`、`brain.start`），都先 abort MCP server task 並 await 它結束再回傳原錯誤；建議把「錯誤時停掉 handle 並等待」抽成可單獨測試的 helper。新增測試：綁定一個 loopback listener 交給該 helper 起 server、模擬後續步驟失敗，斷言 helper 返回後同一個 port 能立即 `bind_mcp_listener` 成功（修正前該測試失敗）。驗證：`cargo test` 全過、`cargo fmt --check` 通過、`cargo clippy` 無新 warning。
