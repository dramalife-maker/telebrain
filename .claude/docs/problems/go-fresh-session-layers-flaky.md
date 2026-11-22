# Go 版 Test_SystemPrompt_FreshSessionReceivesLayers 偶發失敗

- 狀態：已解決（go-rewrite 7e6db6c）
- 症狀：契約測試整套連跑兩次時有一次失敗。單跑 12 次的結果：go-rewrite 2fcebac 失敗 0 次，f9524b5 失敗 1 次。這不是 go-gate-parity-fixes 造成的，之前就有。
- 測試流程：用 `/task` 開 topic，再斷言新 session 收到專案與 thread 兩層系統提示詞。

## 第 1 輪：go-project-commands 1.2

- 假設：`/task` 在背景開 session 並執行原句，斷言可能在注入完成之前就讀取了紀錄（時序競爭）。
- 根因：Go 實作的順序問題，測試本身沒問題。`/task` 背景回合的佔位訊息有時會比斜線指令的確認回覆先送達。
- 改動：改成斜線指令回覆送出後才啟動背景工作（`chat.AfterReply`），並補先紅後綠的測試。
- 預期：單跑 30 次失敗 0 次。
- 實際：修正前約 2/25 失敗；修正後五號跑 60 次、pm2 跑 20 次，都是 0 失敗。

## 教訓

- 斜線指令啟動的背景工作，必須等指令回覆送出後才能開始，否則回覆順序不固定。

## 下一輪前先檢查

- 根因是 Go 實作（注入順序、背景 goroutine）還是測試的等待方式？若在測試，要改 main 的 `contract-tests/`，並確認 Rust 版也照樣通過。
