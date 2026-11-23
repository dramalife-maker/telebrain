## 1. harness 擴充

- [x] 1.1 為 Requirement「Eleventh scenario batch for console APIs, drafts, suggestions and kiro」擴充 harness：先讀 proposal 列出的 spec 與 Rust 版 `src/settings/handlers.rs` 對應 handler（`get_calendar`、`get_changelog`、`get_models`、`toggle_model`、`get_brain`、`check_port`、排程 draft、connector suggest）；假 agent 可模擬 kiro profile 與擷取／建議回應；必要時讓模型清單來源可由測試控制（不連外網）。驗證：harness 單元測試涵蓋新能力；預期轉綠的測試為新增的 harness 單元測試。

## 2. 第十一批情境

- [x] 2.1 [after: 1.1] 主控台 API：月曆、進行中 agent 工作、未覆蓋的待辦情境、changelog、模型清單與開關、`/api/brain`、check-port。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 1.1] 一句話建排程草稿與 AI 建議 connector 設定。驗證：新測試對 Rust 執行檔通過。
- [x] 2.3 [after: 1.1] kiro 當大腦、kiro 工具名稱的權限閘門、mytodo 前綴。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2, 2.3] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一到十一批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次（go-rewrite HEAD，`git archive` 匯出，從根目錄 `.` 建置，`GOWORK=off`，不碰 telebrain-go worktree），回報第十一批在 Go 版失敗的清單；確認未讀寫正式 telebrain.db 與正式 `.brain/`、只連 loopback；README 更新。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。
