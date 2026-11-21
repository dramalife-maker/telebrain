## 1. 下載與通知

- [x] 1.1 在 go-rewrite 執行 `git merge main` 取得第七批契約測試；再落實 Requirement「Document attachment parity」：對照 Rust 版 `src/chat/telegram.rs` 的文件處理、存檔路徑與檔名規則、prompt 通知文字與 `doc_downloads` 寫入，在 Go 的 Telegram 介面與大腦補上；存檔路徑必須限制在工作目錄的 `.brain/temp` 之內（檔名中的路徑分隔符與 `..` 要處理，比照 Rust）。驗證：檔名與路徑規則的 table-driven 測試（含惡意檔名）；通知文字測試；`Test_Document_UploadStoresAndNotifies` 對 Go 執行檔通過。

## 2. 清理

- [x] 2.1 [after: 1.1] 落實 Requirement「Download retention cleanup parity」：背景清理任務、保留期限設定、檔案不存在視為成功、接上共用關閉流程；時間比較使用 `go-schedules` 轉換後的 `+08:00` 格式。驗證：以可注入的時鐘與暫存目錄測試過期清理、檔案已不存在、保留期限變更在下一輪生效。

## 3. 整體驗證

- [x] 3.1 [after: 2.1] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試已搬移部分以 Go 執行檔連跑兩次全綠（第七批 connector／同步兩個測試屬 `go-todo-sync`，除外），且 `contract-tests/` 無修改。
