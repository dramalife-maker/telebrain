## 1. harness 擴充

- [x] 1.1 為 Requirement「Tenth scenario batch for heartbeat, followups, datetime, project tools and send_file」擴充 harness：先讀 `openspec/specs/{heartbeat,heartbeat-checklist-tools,async-mcp-followup,datetime-tools,agent-reply-channel}` 與 Rust 版的心跳、追蹤、`src/mcp/tools.rs` 對應工具；harness 可設定心跳間隔與活躍時段（以測試開始時間計算，不依賴牆鐘時段）、寫入暫存 brain 目錄的 `HEARTBEAT.md`、讓追蹤立即到期、讀取假 Bot API 收到的檔案；假 agent 可依腳本回應心跳與追蹤回合。驗證：harness 單元測試涵蓋新能力，含一個固定「現在」的活躍時段計算測試；預期轉綠的測試為新增的 harness 單元測試。

## 2. 第十批情境

- [x] 2.1 [after: 1.1] 心跳：`heartbeat` 全部與 `heartbeat-checklist-tools` 全部。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 1.1] 追蹤：`async-mcp-followup` 全部。驗證：新測試對 Rust 執行檔通過。
- [x] 2.3 [after: 1.1] 工具：`datetime-tools` 全部、`send_file` 的專案限制、`project_list`、`project_propose`。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2, 2.3] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一到十批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次（go-rewrite HEAD，`git archive` 匯出建置，`GOWORK=off`，不碰 telebrain-go worktree），回報第十批在 Go 版失敗的清單；確認未讀寫正式 telebrain.db 與正式 `.brain/`、只連 loopback；README 更新（含略過的情境）。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。
