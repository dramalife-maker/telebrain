## 0. 同步

- [x] 0.1 在 go-rewrite 執行 `git merge main` 取得第三批契約測試（main 70e7b39），確認 Go 版第三批的失敗清單與 proposal 列的 8 個一致。驗證：merge 無衝突；以 Go 執行檔跑 `contract-tests/` 只有那 8 個失敗。

## 1. 記憶通知

- [x] 1.1 [after: 0.1] 落實 Requirement「Memory notification parity」：對照 Rust 版 `src/main.rs`、`src/mcp/tools.rs`、`src/commands.rs` 的記憶通知流程與 `openspec/specs/explicit-long-term-memory` 的兩個通知 Requirement，在記憶新增與修改成功後（MCP 與 `/remember` 兩條路徑）通知 live 主聊天 session，範圍規則與通知文字比照 Rust 版。驗證：table-driven 單元測試涵蓋全域、限定範圍、無相符、topic、主場 thread 五種情況；記憶通知契約測試對 Go 執行檔通過。

## 2. /agent 切換

- [x] 2.1 [after: 0.1] 落實 Requirement「Agent switch parity」：對照 Rust 版 `src/commands.rs` 的 `/agent` 與 `src/brain.rs` 的切換摘要流程及 `openspec/specs/switch-agent`、`session-reset-summary` 的切換 Requirement，實作管理員限定的 `/agent <名稱>`、保留專案綁定、名稱錯誤或缺少時不改 session、切換前摘要（不限主聊天）、新 session 注入摘要；`/help` 若 Rust 版有列 `/agent` 則一併比照。驗證：指令解析與大腦單元測試；兩個 `/agent` 契約測試對 Go 執行檔通過。

## 3. TTL 到期摘要

- [x] 3.1 [after: 2.1] 落實 Requirement「TTL summary parity」：大腦以可注入的時鐘判斷 slot 是否超過 `session_reset_after_hours`，主聊天先摘要再關閉、之後照常 resume（失敗才開新 session 並注入摘要），非主聊天直接關閉；摘要回合不送 `send_message`、失敗不阻擋也不清除舊摘要；與 `/reset` 共用摘要流程。驗證：`services/brain` 單元測試涵蓋兩個 scenario 與摘要失敗。

## 4. 整體驗證

- [x] 4.1 [after: 1.1, 3.1] `make test`、`make linter`、`make wire` 通過；`contract-tests/` 以 Go 執行檔連跑兩次第一到三批全綠，且 `contract-tests/` 無修改。
