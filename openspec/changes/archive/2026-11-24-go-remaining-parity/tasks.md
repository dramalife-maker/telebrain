## 1. MTProto 相關

- [x] 1.1 落實 Requirement「Oversized documents fall back to the user client」：對照 Rust 版 `src/chat/telegram.rs` 與 `src/telegram_user/` 的過大文件退回，在 Go 的附件下載接上 `go-user-client` 的文件抓取。驗證：以假 Bot API（回報過大）與假 user client 測試成功寫檔與通知、無 user client 時維持失敗通知。
- [x] 1.2 落實 Requirement「Advice source labels look up topic names」：對照 Rust 版的有上限 topic 查詢，在建議來源標籤缺 topic 名稱時查詢。驗證：以假 user client 測試查到名稱、查詢失敗退回既有標籤、查詢次數上限。

## 2. 啟動與桌面

- [x] 2.1 落實 Requirement「Group id preflight and browser launch parity」：先確認 Go 是否已有 `group_id` 預檢與系統匣「用瀏覽器開啟」，在回報說明現況；缺的部分對照 Rust 版補上。驗證：預檢的 table-driven 測試（forum、非 forum 群組、私訊含／不含 topics）；瀏覽器開啟以可替換的開啟函式測試網址與失敗訊息。

## 3. 整體驗證

- [x] 3.1 [after: 1.1, 1.2, 2.1] `make test`、`make linter`、`make wire` 通過；`git archive HEAD` 匯出後以 go.work 建置成功；契約測試第一到十一批以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。

## 4. 擁有者驗收

- [ ] 4.1 [after: 3.1] 擁有者在 Go 版（已登入使用者帳號）傳一個超過 Bot API 下載上限的文件給大腦，確認能下載並通知；從系統匣選「用瀏覽器開啟」確認以系統瀏覽器開到主控台（與系統匣「開啟視窗」同一網址）。
