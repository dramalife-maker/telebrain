## 1. 確認 agent 行為

- [x] 1.1 Spike（設計「先確認各 agent 何時會詢問權限」）：在測試環境（不得使用正式資料庫或正式 bot）確認 claude-code、kiro、cursor 三個 profile 在 Auto 模式下，讀檔、搜尋、寫檔、執行是否會呼叫 `PermissionGate::on_permission`，以及 `PermissionAsk.raw` 中路徑欄位名稱；需要時調整 profile 參數讓讀取必須詢問。驗證：結果以註解寫在路徑擷取函式旁，並以各 profile 的 raw 範例作為 1.2 的測試資料；回報中列出每個 profile 的結論。

## 2. 權限與提示

- [x] 2.1 [after: 1.1] 實作「Read-only project access during advice discussion turns」的權限部分（設計「建議討論輪次旗標」「權限檢查」）：`SessionSlot.advice_turn`、`ask_paths`、路徑正規化與前綴比較、`GlobalGate` 在 advice 輪次的放行與拒絕＋稽核；旗標在所有結束路徑清除。驗證：`cargo test` 涵蓋 Read inside an enabled project、Write is denied、Similar path prefix is outside、執行與無法判定路徑被拒、Ordinary turn unchanged（既有 gate 測試期望不變）、錯誤與逾時後旗標清除。
- [x] 2.2 [after: 2.1] 實作 prompt 附註（設計「Prompt 附註」）：advice 輪次附上可讀專案清單或「目前沒有可讀取的專案。」；無法強制讀取權限的 profile 不附可讀說明。驗證：brain 測試涵蓋有專案、無專案、不支援 profile 三種附註；`cargo test`、`cargo clippy --all-targets`、`cargo fmt --check` 通過。
