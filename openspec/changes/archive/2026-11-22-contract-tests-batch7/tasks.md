## 1. 假服務擴充

- [x] 1.1 為 Requirement「Seventh scenario batch for attachments and todo sync」擴充假服務：先讀 proposal 列出的五個 capability spec，以及 Rust 版 `src/chat/telegram.rs`（附件下載）、文件清理、`src/sync/`（或同步相關模組）、`src/mcp/tools.rs` 的 connector 參數工具與 `src/settings/handlers.rs` 的 connector／sync API；假 Bot API 支援 `getFile` 與檔案下載；新增假外部 MCP 伺服器（Streamable HTTP，只綁 loopback），記錄工具呼叫與參數，可依腳本回傳結果或錯誤。驗證：harness 單元測試涵蓋新假服務；預期轉綠的測試為新增的 harness 單元測試。

## 2. 第七批情境

- [x] 2.1 [after: 1.1] 附件：`telegram-document-upload` 三條、`doc-download-cleanup` 四條。驗證：新測試對 Rust 執行檔通過。
- [x] 2.2 [after: 1.1] connector：`todo-sync-connectors` 六條、`todo-connector-params` 五條。驗證：新測試對 Rust 執行檔通過。
- [x] 2.3 [after: 2.2] 同步：`todo-sync` 四條（連結、執行、排程與手動、狀態），含缺必要參數時暫停推送。驗證：新測試對 Rust 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.3] 依 README 以 Rust 執行檔連跑兩次 `go test ./...` 全綠（第一到七批），gofmt／vet 乾淨；另以 Go 版執行檔跑一次（從 go-rewrite HEAD 以 `git archive` 匯出到暫存目錄建置，`GOWORK=off`，不碰 telebrain-go worktree），回報第七批在 Go 版失敗的清單；確認未讀寫正式 telebrain.db、只連 loopback；README 更新（含略過的情境）。若發現 Rust 版與 spec 不符，記錄並回報，不修改 Rust。
