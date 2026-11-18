## 1. 加固

- [x] 1.1 符合「Open suggestion list is untrusted reference data」與「Inbound-only re-evaluation cannot resolve」：未結案清單放進明確標示不可信的區塊並清理換行、控制字元與 `<`、`>`；duplicate 以 info 記錄 batch id、duplicate_of、來源；只由 inbound 觸發的再判斷回 resolved 視為無效輸出（走既有失敗處理），prompt 依觸發來源說明可用結果，有 outbound 時維持三種結果。驗證：src/inbox/advice.rs 測試涵蓋三個 scenario（修改前失敗），`cargo test` 全過、`cargo fmt --check`、`cargo clippy` 無新 warning。