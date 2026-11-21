## 1. 假 agent 與 harness 擴充

- [x] 1.1 為 Requirement「Third scenario batch for session resume, agent switch and memory notifications」擴充假 agent 與 harness：先讀 `openspec/specs/{session-persistence,switch-agent,session-reset-summary,explicit-long-term-memory}` 與 Rust 版 `src/brain.rs`、`src/commands.rs` 的 resume、`/agent` 與記憶通知流程；讓假 agent 能回應或依腳本拒絕 `session/resume` 並記錄收到的 session id；harness 支援在同一份暫存資料庫上重啟受測執行檔、設定兩個以上的 agent。驗證：harness／internal 單元測試涵蓋新能力；預期轉綠的測試為新增的 harness 單元測試。

## 2. 第三批情境

- [x] 2.1 [after: 1.1] session resume：`session-persistence` 兩個 Requirement（重啟後不主動 resume、訊息到達才 resume 且不重注入 briefing、resume 失敗時靜默開新 session）。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 1.1] `/agent` 切換：`switch-agent` 三個 Requirement 與 `session-reset-summary` 的 agent 切換兩個 Requirement（切換成功、名稱錯誤或缺少時不改 session、切換前摘要、新 session 收到摘要）。驗證：新測試對 Rust 執行檔通過。
- [x] 2.3 [after: 1.1] 記憶通知：`explicit-long-term-memory` 新增與修改通知兩個 Requirement 的各 scenario（全域通知所有主聊天、限定範圍只通知相符 session、無相符 session 不通知、topic 不通知、有設定主場 thread 時只通知主場）。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2, 2.3] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一到三批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次，回報第三批哪些測試在 Go 版失敗（作為下一份 Go change 的清單）；確認未讀寫正式 telebrain.db、只連 loopback；README 更新。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。
