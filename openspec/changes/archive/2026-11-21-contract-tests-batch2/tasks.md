## 1. 假 agent 擴充

- [x] 1.1 為 Requirement「Second scenario batch for commands, memory and session summaries」擴充假 agent 與 harness：先讀 `openspec/specs/{chat-allowlist,brain-session-reload,explicit-long-term-memory,session-reset-summary}` 與 Rust 版 `src/commands.rs`、`src/brain.rs` 的對應流程；讓假 agent 能依腳本回應摘要請求、記錄每個 session 收到的 briefing 與注入內容、可模擬摘要失敗；harness 提供設定管理員、送斜線指令、讀記憶的輔助。驗證：harness／internal 單元測試涵蓋新腳本能力。

## 2. 第二批情境

- [x] 2.1 [after: 1.1] 斜線指令與重置：`chat-allowlist` 管理員限定、`brain-session-reload` 的 `/reset` 與 `/help`。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 1.1] 長期記憶：`/remember` 新增／列出／刪除、MCP 記憶四工具、大小限制、chat／thread 範圍、新 session 收到記憶清單。驗證：新測試對 Rust 執行檔通過。
- [x] 2.3 [after: 2.1, 2.2] 重置摘要：重置前產生摘要、新 session 收到摘要、摘要失敗不阻擋重置也不清除舊摘要。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.3] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一批＋第二批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次，回報哪些第二批測試在 Go 版失敗（預期多數失敗，作為下一份 Go change 的清單）；確認未讀寫正式 telebrain.db、只連 loopback；README 更新。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。

