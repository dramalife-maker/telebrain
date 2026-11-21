# Go 版 Test_SystemPrompt_FreshSessionReceivesLayers 偶發失敗

- 狀態：調查中（排進 `go-project-commands` 1.2）
- 症狀：契約測試整套連跑兩次時有一次失敗。單跑 12 次的結果：go-rewrite 2fcebac 失敗 0 次，f9524b5 失敗 1 次。這不是 go-gate-parity-fixes 造成的，之前就有。
- 測試流程：用 `/task` 開 topic，再斷言新 session 收到專案與 thread 兩層系統提示詞。

## 第 1 輪：go-project-commands 1.2

- 假設：`/task` 在背景開 session 並執行原句，斷言可能在注入完成之前就讀取了紀錄（時序競爭）。
- 改動：待定。
- 預期：單跑 30 次失敗 0 次。
- 實際：待回報。

## 下一輪前先檢查

- 根因是 Go 實作（注入順序、背景 goroutine）還是測試的等待方式？若在測試，要改 main 的 `contract-tests/`，並確認 Rust 版也照樣通過。
