## 1. 實作

- [x] 1.1 落實 Requirement「Schedule target changes respect the allow-list」：把建立時的允許名單檢查抽成共用函式，在排程 edit command 修改 `chat_id`／`message_thread_id` 時套用，HTTP 與 MCP 兩條路徑都經過同一個 command。驗證：application 層 table-driven 測試（改到允許／不允許的聊天、只改 thread、不改目標）；controller 與 MCP 工具各一個拒絕案例，確認資料未變。

- [x] 1.2 落實 Requirement「Chat replies deliver files」：對照 Rust 版一般對話回覆送檔的流程，以 `Messenger.SendFile` 取代「已傳送檔案」文字，順序、說明文字與失敗處理比照 Rust。驗證：以假 Messenger／假 Bot API 測試回覆帶一個與多個檔案、送檔失敗時的行為。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試已搬移部分以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改。
