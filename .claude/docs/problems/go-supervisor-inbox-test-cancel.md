# Go 版 Test_Supervisor_StartsTheInboxAfterTelegram 偶發失敗

- 狀態：已解決（main c35ec67，封存 587ea23）。原因是測試的等待條件，三條同樣寫法的測試都已修正，產品程式沒改。「後續候選」由 `tray-exit-during-startup` 確認。
- 症狀：ai-provider-entity 驗收期間失敗一次，訊息是 `telegram hello: sendMessage: context canceled`。
- 相關：`go-heartbeat-tick-attach-race.md`。0aa4ba6 把問候改到所有元件啟動之後才送出。

## 第 1 輪

- 假設（pm2）：這個測試一看到收件匣啟動就取消 context，此時問候訊息可能還在送，所以是測試的等待條件問題，不是產品問題。
- 改動：讓測試等問候送出後才取消；先用延遲注入做出決定性重現，例如延後假 Bot API 對 sendMessage 的回應。
- 預期：重現情境修正前必紅、修正後必綠。
- 實際：假設成立，是測試的等待條件問題。
  - 原因：`runRunning` 先啟動收件匣，再送問候，最後才進入等套用請求的迴圈。測試一看到收件匣啟動就取消，問候還在傳送時，`Run` 回傳 `telegram hello: sendMessage: context canceled`。產品程式未改。
  - 決定性重現：假 Bot API 的 `sendMessage` 延後 300ms 回應（`fakeTelegram.sendDelay`），舊的等待條件穩定失敗，訊息與回報相同。
  - 改法：取消前呼叫 `waitForRunningLoop`。它送一個一定被拒絕的套用請求（把存下的 port 在套用前佔住）；只有等待迴圈會回覆套用請求，收到回覆代表問候已送完。延遲注入保留在測試裡。
  - 紅：延遲加舊等待條件。綠：延遲加新等待條件。
  - 同一寫法的另外兩個測試比照處理（tasks 1.1b）：`Test_Supervisor_RestartsTheSyncWhenSettingsAreApplied_WithoutOverlap`、`Test_Supervisor_StartsTheUserClientAfterTelegram_AndRoutesItsAlertHome`。紅：只加 300ms 延遲時，兩條都回 `Run returned telegram hello: sendMessage: context canceled`。綠：取消前加 `waitForRunningLoop` 後通過。
  - 觀察（未改）：在啟動途中取消（問候或 `getMe` 傳送中），`Run` 回傳錯誤而不是 nil。
- 後續候選（pm1）：使用者在啟動途中從系統匣按「結束」時，這個錯誤可能被當成「伺服器意外停止」並跳出錯誤視窗。要先確認系統匣的結束流程會不會走到這條路，再決定要不要修：關機時的 context 取消應視為正常結束。
