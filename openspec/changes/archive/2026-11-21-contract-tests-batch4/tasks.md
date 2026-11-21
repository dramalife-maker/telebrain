## 1. harness 擴充

- [x] 1.1 為 Requirement「Fourth scenario batch for topic, project and system prompt commands」擴充假 Bot API、假 agent 與 harness：先讀 `openspec/specs/{close-topic-command,switch-project,session-system-prompt,task-project-routing}` 與 Rust 版 `src/commands.rs`、`src/brain.rs` 的對應流程；假 Bot API 支援建立／關閉 forum topic 並記錄請求；harness 可設定已啟用的專案（含暫存目錄作為路徑）；假 agent 可依腳本回應 `/task` 擷取並記錄每個 session 的工作目錄與收到的系統提示詞。驗證：harness／internal 單元測試涵蓋新能力；預期轉綠的測試為新增的 harness 單元測試。

## 2. 第四批情境

- [x] 2.1 [after: 1.1] `/close`：`close-topic-command` 三條 Requirement。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 1.1] `/project` 與系統提示詞：`switch-project` 五條與 `session-system-prompt` 四條 Requirement。驗證：新測試對 Rust 執行檔通過。
- [x] 2.3 [after: 1.1] `/task`：proposal 列出的 `task-project-routing` 六條 Requirement。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2, 2.3] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一到四批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次（從已 commit 的 go-rewrite 匯出到暫存目錄建置，`GOWORK=off`，不碰 telebrain-go worktree），回報第四批在 Go 版失敗的測試清單；確認未讀寫正式 telebrain.db、只連 loopback；README 更新。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。
