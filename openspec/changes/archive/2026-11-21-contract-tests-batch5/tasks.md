## 1. harness 擴充

- [x] 1.1 為 Requirement「Fifth scenario batch for schedules」擴充 harness：先讀 `openspec/specs/schedule-management` 與 Rust 版 `src/scheduler.rs`、`src/mcp/tools.rs` 的 `schedule_*` 工具、排程 HTTP API；提供呼叫排程 MCP 工具與 API 的輔助、斷言假 Bot API 收到的排程訊息、讓假 agent 回應 agent 型排程；評估以 `poll_interval_seconds` 縮短依時間觸發測試的可行性。驗證：harness 單元測試涵蓋新輔助；預期轉綠的測試為新增的 harness 單元測試。

## 2. 第五批情境

- [x] 2.1 [after: 1.1] 排程資料：欄位與驗證、共用建立驗證、週期與單次的下次執行時間計算與單次到期、摘要含內容、依 id 取得、刪除與狀態篩選、規則預覽。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 1.1] 排程執行：靜態排程原文送出、agent 排程經目錄 agent 執行、不保存 run 紀錄與可恢復 session、失敗經聊天回報、生命週期轉換、暫停與恢復、執行結果記錄、`schedule_execute` 立即執行不推進生命週期且大腦可用；依時間觸發只在 90 秒內可完成時納入。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一到五批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次（從已 commit 的 go-rewrite 匯出到暫存目錄建置，`GOWORK=off`，不碰 telebrain-go worktree），回報第五批在 Go 版失敗的測試清單；確認未讀寫正式 telebrain.db、只連 loopback；README 更新（含略過的依時間觸發情境）。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。
