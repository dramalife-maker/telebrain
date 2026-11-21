## 1. 假 agent 與 harness 擴充

- [x] 1.1 為 Requirement「Sixth scenario batch for project permissions, resume and catalog」擴充假 agent 與 harness：先讀 `openspec/specs/{task-project-routing,desktop-project-catalog}` 與 Rust 版 `src/permissions.rs`、`src/brain.rs`、`src/commands.rs`、`src/settings/handlers.rs` 的對應流程；假 agent 可依腳本送 `session/request_permission`（kind、title）並記錄回應；harness 可觀察 audit log。驗證：harness 單元測試涵蓋新能力；預期轉綠的測試為新增的 harness 單元測試。

## 2. 第六批情境

- [x] 2.1 [after: 1.1] 權限閘門：唯讀／可寫 × read／write（edit）／execute × MCP 白名單，唯讀寫入被拒時有 audit log；無專案的 session 不受影響。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 1.1] resume 重新推導：專案路徑、專案被移除時退回固定目錄、agent 與 model／effort、agent 被移除或停用時退回預設 agent。驗證：新測試對 Rust 執行檔通過。
- [x] 2.3 [after: 1.1] 專案管理：`/api/projects` CRUD（含路徑不存在被拒、預設 writable false／enabled true）、`/project list/add/writable/remove` 的回覆與資料效果。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2, 2.3] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一到六批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次（從已 commit 的 go-rewrite 以 `git archive` 匯出到暫存目錄建置，`GOWORK=off`，不碰 telebrain-go worktree），回報第六批在 Go 版失敗的清單；確認未讀寫正式 telebrain.db、只連 loopback；README 更新。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。
