## 1. 受限 session

- [x] 1.1 實作修改後的「Call sites open sessions with fixed SessionMode defaults」的共用暫存目錄：把 `schedule-nl-create` 在 `src/schedule_draft.rs` 中建立／刪除空暫存資料夾的邏輯抽到新檔 `src/agents/scratch_dir.rs`（RAII guard：建立唯一空資料夾、drop 時刪除、刪除失敗只記 log），drafter 改用它。驗證：`scratch_dir` 單元測試（建立後為空、drop 後不存在、同時建立兩個路徑不同）；drafter 既有測試期望值不變且通過。
- [x] 1.2 [after: 1.1] 分類器改為受限 session：`src/inbox/classifier.rs` 的 `AcpRequestClassifier` 以 `SessionMode::Auto`、`mcp_servers` 空、cwd 為 `scratch_dir` 開 session，分類結束（含錯誤）後刪除；模組註解改為描述新設定。驗證：以假 backend 或抽出的選項建構函式測試 mode、mcp_servers、cwd 與結束後目錄不存在（成功與錯誤兩條路徑）；inbox 既有測試期望值不變；`cargo test`、`cargo clippy --all-targets`、`cargo fmt --check` 通過。
