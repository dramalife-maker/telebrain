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

## 啟動途中結束（tray-exit-during-startup）

- 1.1 確認：問題存在。假 Bot API 讓 `getMe` 或問候訊息不回應，修正前：
  - 真正的前景執行檔收到 `Ctrl+Break`（Go 視為 `os.Interrupt`）：兩個時間點都以 1 結束，印出 `error: telegram …: interrupt signal received`。啟動完成後再送則以 0 結束。
  - 系統匣「結束」：不跳錯誤視窗，但收尾回傳 `telegram …: context canceled`，行程以 1 結束，log 有 ERROR。
  - 系統匣模式下 context 由訊號取消（沒有按「結束」）：跳錯誤視窗，內容是 `telegram hello: … interrupt signal received`。
  - Windows 登出或關機（讀 Wails v3.1.0 原始碼推斷，未實測）：`WM_ENDSESSION` 呼叫 `Quit()`，之後走和「結束」相同的收尾。
- 注意：由訊號取消時，錯誤鏈裡是 context 的取消原因（`interrupt signal received`），`errors.Is(err, context.Canceled)` 為 false。判斷要同時比對 `context.Cause(ctx)`。
- 1.2 修正：改在 `desktop.Lifecycle`（系統匣與前景模式共用）。服務被要求停止，且回傳的錯誤只是那次取消時，視為正常結束並記一行 `the server stopped as asked`。算作「那次取消」的錯誤有三種：`context.Canceled`、`context.Cause(ctx)`、執行中的資料庫敘述被中斷（`rdbms.IsInterrupted`）。
  - 第三種是修正途中發現的：寫入執行中被取消時，SQLite 回 `interrupted (9)`，不包含任何 context 錯誤。啟動時的 migration 就是寫入。用很慢的寫入加 300ms 後取消，可以穩定重現。
  - 紅：系統匣「結束」與訊號兩條路徑、前景模式 Ctrl+C、`Lifecycle` 的三個「被要求停止」情境、中斷寫入的兩個情境。綠：全部通過；真正的前景執行檔在 `getMe` 與問候傳送中收到 `Ctrl+Break`，都以 0 結束。
  - 真正的啟動失敗（token 被拒）仍跳視窗、以非 0 結束。
  - 未涵蓋：系統匣模式的組裝（開資料庫與 migration）在 `Lifecycle` 之前；那段期間只有主控台訊號能取消它，沒有改。
  - 觀察（未改）：關機時排程器若正在讀資料庫，會把被取消的讀取記成 ERROR（`the scheduler could not list the due schedules`）。任何一次關機都可能出現。

## 看到元件啟動就檢查問候或取消（tray-exit-during-startup 1.5）

- 原因同第 1 輪：看到的跡象（元件啟動、問候請求抵達假 Bot API）都早於問候完成。產品程式未改。
- 掃描範圍：`services/supervisor` 的全部測試。本次改兩條，延遲注入保留在測試裡：

| 測試 | 延遲注入 | 修正前（紅） | 改法（之後綠） |
|---|---|---|---|
| `Test_Supervisor_Preflight_AbortsOnAForumWithoutRights` | 假收件匣記下啟動後多停 300ms（`recordingInbox.startDelay`） | `denied sends 0, blocked inbox "", plain sends 0` | 等到 `sendMessage` 出現再檢查 |
| `Test_Supervisor_Run_SwitchesFromSetupToRunning_AfterApply`（本次掃描新找到） | `sendMessage` 延後 300ms（`fakeTelegram.sendDelay`） | `Run returned telegram hello: sendMessage: context canceled` | 取消前呼叫 `waitForRunningLoop` |

- 先前已改、延遲注入仍在：`Test_Supervisor_StartsTheInboxAfterTelegram`、`Test_Supervisor_RestartsTheSyncWhenSettingsAreApplied_WithoutOverlap`、`Test_Supervisor_StartsTheUserClientAfterTelegram_AndRoutesItsAlertHome`。
- 看過、不用改：
  - `Test_Supervisor_GreetsOnlyAfterEveryComponentIsStarted`：先等問候才檢查各元件；各元件的 `Start` 返回後才會送問候。
  - `Test_Supervisor_ManualSyncWorksBeforeTelegramIsConnected`：啟動途中取消，但不檢查 `Run` 的回傳值。
  - `Test_Supervisor_StartsTheSyncBeforeTelegram_AndStopsItWhenRunEnds`、`Test_Supervisor_Run_ReturnsError_GetMeFails`、Preflight 的拒絕那半段：等 `Run` 自己結束，不取消。
  - `Test_Supervisor_SetupMode_AnnouncesItsURL`、`port_conflict_test.go`、`Test_Supervisor_Run_RejectsApply_NoSettings`：不檢查問候，也不檢查取消的結果。
