## 1. 實作

- [x] 1.1 落實 Requirement「Todo destination parity」：對照 Rust 版 `src/inbox/sink.rs`、`src/settings/handlers.rs` 的目的地設定與 `openspec/specs/inbox-todo-destination`，抽出 sink 介面（mytodo、mcp_agent），候選加入待辦改走 sink；記錄 id 標記；`mcp_agent` 以一次性隔離 session（只掛目的地 MCP、無其他工具）執行；設定遮罩沿用既有 `SecretMask`。驗證：sink 單元測試；第九批 `Test_Inbox_TodoDestination_*` 對 Go 執行檔通過。
- [x] 1.2 [after: 1.1] 落實 Requirement「Sinks are idempotent and do not leak the token」：依 `docs/design/go-inbox-db.md` 第 5 節實作 mytodo 去重（先確認 Rust `todos.source` 的 JSON 形狀）、token 過濾、切換目的地清 token、token 經 header／env 傳遞。驗證：決定性測試「建立待辦後、標記 captured 前中斷，租約過期重試回傳同一 id」（以可注入時鐘與可中斷的假流程）；假 agent 回顯 token 時 `last_error` 與 log 不含 token；切換目的地後 URL 與 token 已清空；掛載參數不含 token。

## 2. 整體驗證

- [x] 2.1 [after: 1.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到八批與第九批目的地兩項以 Go 執行檔連跑兩次全綠（主動建議與討論屬後續規格，除外），且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。
