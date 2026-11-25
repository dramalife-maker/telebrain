# Go 版 Test_Heartbeat_MissingFile_Skips 偶發失敗

- 狀態：已解決（main 0aa4ba6，go-heartbeat-attach-before-ready；問候改在所有元件啟動之後送出）
- 症狀：五號在 remove-scheduler-timezone 跑整套契約測試時失敗一次。預期 `skipped` 加上心跳清單缺檔的原因，實際回 `skipped/heartbeat_unavailable`。
- 相關：`go-task-extraction-fallback-flaky.md`，同樣是背景工作和測試步驟的時序問題。

## 第 1 輪

- 根因（五號依時間序列判斷）：harness 的 `Start` 一看到問候訊息就回傳，但心跳的 `Handle.Attach` 在問候之後才執行（`services/conversation/heartbeat.go` 的 `startHeartbeat`）。測試接著馬上打 test tick 路由，如果落在這段空窗，`controllers/testticks` 就回 `heartbeat_unavailable`。這屬於啟動順序的競態；正式環境在這段空窗觸發的心跳也會被跳過，只是空窗很短。
- 改動：讓心跳在送出問候（也就是對外宣告就緒）之前完成附掛，或讓 tick 路由等附掛完成。必須用決定性測試證明，例如注入延遲附掛：修正前必紅、修正後必綠，不以重跑次數當證據。
- 預期：延遲附掛的情境下，問候之後立刻打 tick，仍回清單缺檔的原因。
- 改動（實作）：根因比預期更廣。問候不只早於心跳附掛，也早於整個 `Conversation.Start`（排程器、followup 通知、討論附掛）以及使用者帳號與收件匣 runner（test tick 路由用到的 advice runner 也在這裡）。`services/supervisor` 的 `runRunning` 改成：驗證 bot（getMe、preflight）→ 啟動對話 → 啟動使用者帳號 → 啟動收件匣 → 最後才送問候。問候失敗仍使 Run 回錯誤，已啟動的元件由 defer 停止。
- 決定性測試：`services/supervisor/announce_test.go` 的 `Test_Supervisor_GreetsOnlyAfterEveryComponentIsStarted`。三個元件的啟動各自注入延遲（最多等 300 ms 看有沒有問候出現），完成啟動時記下當下已送出的訊息數；斷言三者都是 0。結果與時間無關，因為問候只在三者都回傳之後才送。
- 實際：
  - 紅：把 `services/supervisor/supervisor.go` 還原成 HEAD（問候在 `Conversation.Start` 之前）：`--- FAIL … conversation finished starting after 1 message(s) were sent: map[conversation:1 inbox:1 user client:1]`。
  - 綠：套用修正後同一測試通過；另一個變異（問候移到使用者帳號之前）也被同一測試抓到（`user client finished starting after 1 message(s) were sent`）。`make test`、`make linter`、`make wire`、`make build` 通過，契約測試全套（`GOWORK=off`）一次全綠。
- 未覆蓋：這個測試證明「問候在元件啟動之後」，不重現原本契約測試的毫秒級空窗；`Test_Heartbeat_MissingFile_Skips` 本身仍是間接驗證。
