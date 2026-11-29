# Go 版 Test_Supervisor_StartsTheInboxAfterTelegram 偶發失敗

- 狀態：修正中（規格 `supervisor-test-and-provider-save`，任務限時約 30 分鐘）
- 症狀：ai-provider-entity 驗收期間失敗一次，訊息是 `telegram hello: sendMessage: context canceled`。
- 相關：`go-heartbeat-tick-attach-race.md`。0aa4ba6 把問候改到所有元件啟動之後才送出。

## 第 1 輪

- 假設（pm2）：這個測試一看到收件匣啟動就取消 context，此時問候訊息可能還在送，所以是測試的等待條件問題，不是產品問題。
- 改動：讓測試等問候送出後才取消；先用延遲注入做出決定性重現，例如延後假 Bot API 對 sendMessage 的回應。
- 預期：重現情境修正前必紅、修正後必綠。
- 實際：（待填）
