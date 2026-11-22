## 1. 實作

- [x] 1.1 落實 Requirement「Todo sync runs without Telegram」：把待辦同步服務從 `conversation.Service` 移到 supervisor，與 conversation 並列；資料庫與設定可用就啟動，設定套用時重啟，接上共用關閉流程；第一輪時間與間隔對照 Rust 版 `src/main.rs`、`src/todo_sync/engine.rs`。驗證：無 Telegram 設定時手動觸發成功的測試；設定重新套用時舊迴圈停止、新迴圈啟動且不並行的測試；關閉時同步迴圈結束的測試。

- [x] 1.2 查 `Test_Task_ExtractionFallback` 在 Go 版的偶發失敗（記錄見 `.claude/docs/problems/go-task-extraction-fallback-flaky.md`，單跑數十次難以重現，整套連跑時偶發）：先讀前一個同類問題 `go-fresh-session-layers-flaky.md` 的根因（背景工作與指令回覆的順序），檢查 `/task` 擷取失敗退回路徑是否有同類競態；可用 `-count`、並行與 CPU 壓力提高重現率。根因在 Go 就修並補先紅後綠的測試；在測試本身就只回報，不改 `contract-tests/`。驗證：回報根因與重現方式；若根因在 Go 則整套契約連跑 5 次該測試 0 失敗；若根因在測試 helper，以根因報告結案，修正交由 main 的 `contract-tests-helper-race`。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到七批以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改。
