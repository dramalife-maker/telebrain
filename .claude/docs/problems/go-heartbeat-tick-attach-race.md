# Go 版 Test_Heartbeat_MissingFile_Skips 偶發失敗

- 狀態：修正中（規格 `go-heartbeat-attach-before-ready`）
- 症狀：五號在 remove-scheduler-timezone 跑整套契約測試時失敗一次。預期 `skipped` 加上心跳清單缺檔的原因，實際回 `skipped/heartbeat_unavailable`。
- 相關：`go-task-extraction-fallback-flaky.md`，同樣是背景工作和測試步驟的時序問題。

## 第 1 輪

- 根因（五號依時間序列判斷）：harness 的 `Start` 一看到問候訊息就回傳，但心跳的 `Handle.Attach` 在問候之後才執行（`services/conversation/heartbeat.go` 的 `startHeartbeat`）。測試接著馬上打 test tick 路由，如果落在這段空窗，`controllers/testticks` 就回 `heartbeat_unavailable`。這屬於啟動順序的競態；正式環境在這段空窗觸發的心跳也會被跳過，只是空窗很短。
- 改動：讓心跳在送出問候（也就是對外宣告就緒）之前完成附掛，或讓 tick 路由等附掛完成。必須用決定性測試證明，例如注入延遲附掛：修正前必紅、修正後必綠，不以重跑次數當證據。
- 預期：延遲附掛的情境下，問候之後立刻打 tick，仍回清單缺檔的原因。
- 實際：（待填）
