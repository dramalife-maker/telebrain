## 1. 嚴格解析

- [x] 1.1 實作「Classifier answers are parsed strictly」：`src/inbox/classifier.rs` 的 `parse_yes_no` 改為正規化後完全比對（規格範例表），無法判讀時重開 session 重問一次，仍無法判讀回傳含截斷回答的錯誤；每則判讀以 debug log 記錄訊息 id 與結果（不記內容）。驗證：單元測試涵蓋範例表每一列；以 `classify_with_backend` 的假 backend 測試 Refusal is not a no、Retry succeeds（兩次 session）、Retry fails；既有 inbox 與 classifier 測試期望值不變；`cargo test`、`cargo clippy --all-targets`、`cargo fmt --check` 通過。

