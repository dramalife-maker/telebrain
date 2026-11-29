## 1. 修正

- [x] 1.1 `Test_Supervisor_StartsTheInboxAfterTelegram`：先讀 `.claude/docs/problems/go-supervisor-inbox-test-cancel.md`。用延遲注入做出決定性重現，例如延後假 Bot API 對 sendMessage 的回應；確認原因後，改成等問候送出才取消 context。若原因在產品程式，就修產品並照實回報。驗證：重現情境修正前必紅、修正後必綠，紅綠結果填進問題紀錄。時限約 30 分鐘：到時找不到決定性重現，就把試過的方法記進問題紀錄、維持觀察中，繼續做 1.2。
- [x] 1.1b 同樣寫法的另外兩個測試 `Test_Supervisor_RestartsTheSyncWhenSettingsAreApplied_WithoutOverlap`、`Test_Supervisor_StartsTheUserClientAfterTelegram_AndRoutesItsAlertHome`，比照 1.1 加上延遲注入，並在取消前呼叫 `waitForRunningLoop`。驗證：各自修正前必紅、修正後必綠，結果補進問題紀錄。
- [x] 1.2 落實 Requirement「Provider saves never fail with a server error」：存檔在同一個交易內處理名稱互換（例如先改成暫存名稱，再改成目標名稱）；存檔前先驗證 id 存在、名稱不重複，錯誤回 400 和欄位錯誤。驗證：單元測試涵蓋互換名稱成功、重複名稱 400、id 不存在 400，並確認失敗時資料不變；契約測試以 API 驗證互換名稱。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。
