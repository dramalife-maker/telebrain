## 1. 登入與 session

- [x] 1.1 落實 Requirement「User-client login API parity」：先讀 `openspec/specs/{telegram-user-client,grammers-login,user-client-api-creds,mtproto-receive}` 與 Rust 版 `src/telegram_user/`、`src/settings/handlers.rs` 的 user-client 路由；以 `github.com/gotd/td` 實作登入流程與四個路由（比照 Rust 的 JSON 與文字），session 存在資料目錄的獨立檔案並加進 `.gitignore`，檔案權限只限目前使用者；`api_id`／`api_hash` 寫入設定；狀態回應不含 session 與 `api_hash`；登入流程的 MTProto 呼叫抽成介面以便以假實作測試。驗證：controller 與 application 測試以假 MTProto 介面涵蓋送碼、驗證碼、2FA、錯誤碼與狀態不洩漏機密；重啟後以保存的 session 重開的測試。

## 2. 收訊

- [x] 2.1 [after: 1.1] 落實 Requirement「Long-lived receive produces observed messages」：Update 轉觀測訊息（欄位與 Rust `ObservedMessage` 一一對應，含 mention／reply-to-operator 判定）、交給可替換的下游介面且不阻塞 update pump、idle stall 重連、重試預算與超出預算時的停用／通知／需重新登入標示，對照 Rust `src/telegram_user/receive.rs`、`supervision.rs`；接上共用關閉流程。驗證：映射的 table-driven 測試（群組、私訊、topic、媒體、外送、mention）；以假連線測試 stall 重連、預算用盡只通知一次、關閉時迴圈結束。
- [x] 2.2 [after: 1.1] 落實 Requirement「Recent dialogs are listed」：比照 Rust 的欄位與未連線時的回應。驗證：以假用戶端測試清單與未連線回應。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試已搬移部分以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；未設定使用者帳號時其他功能不受影響；AGENTS.md 註明切換到 Go 版需重新登入一次。

## 4. 擁有者驗收

- [ ] 4.1 [after: 3.1] 擁有者在 Go 版設定頁以真實帳號完成登入（含 2FA 若有），重啟後確認不需重新登入；在白名單群組發一則訊息，確認日誌出現對應的觀測訊息；確認 session 檔未進版控。
