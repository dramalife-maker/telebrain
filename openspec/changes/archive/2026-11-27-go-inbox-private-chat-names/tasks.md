## 1. 修正

- [x] 1.1 落實 Requirement「Private chat names do not depend on update entities」：先確認根因（短更新 updateShortMessage 轉成一般訊息後 `tg.Entities` 沒有該使用者），再在 `services/userclient` 補名稱來源：接收時把每次更新看到的 users 記進共用名稱快取，並以最近對話列表與既有連線的查詢（gotd peer 儲存或 access hash 查詢，限時五秒、不開新 session）補缺；`observe` 在 entities 沒有該使用者時改用快取。驗證：單元測試涵蓋「短更新無 entities 但快取有名稱 → 聊天名稱與寄件人都有值」「完全查不到 → 仍被觀察、名稱為空」「群組與頻道行為不變」（既有 `mapping_test.go` 案例保持綠）。
- [x] 1.2 落實 Requirement「Missing chat title is resolved before Advice delivery」：`services/inbox/advice.go` 在送出前，比照 `withTopicTitle` 補聊天名稱（來源可沿用 `HubTitles` 或 1.1 的名稱快取），查到就以 `SetSourceTitles` 寫回；查不到維持現有 id 標籤；已送出的建議不改。驗證：單元測試涵蓋「無名稱私聊批次送出時取得名稱並寫回、重新載入後仍在」「查不到時通知為 `Chat <id>（名稱暫時無法取得）` 且送出成功」「已有名稱的不查」。
- [x] 1.3 落實 Requirement「Observed-message log records values」：`services/userclient/service.go` 的 `LogConsumer` 記 `thread_id`、`chat_title` 的值，nil 記為空；不記訊息內容。驗證：以 `slog` 測試 handler 斷言輸出為值而非位址。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2, 1.3] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 重啟後，擁有者在白名單內的私聊收到訊息並觸發主動建議時，通知與控制台的來源顯示對方名稱，不再是 id。
