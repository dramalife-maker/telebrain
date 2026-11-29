## 1. 確認與修正

- [x] 1.1 先確認問題是否存在：用延遲注入（例如假 Bot API 延後回應 `getMe` 或 `sendMessage`），在啟動途中觸發系統匣的結束流程（或它呼叫的同一個 shutdown 路徑）與前景模式的 Ctrl+C 路徑，看會不會跳錯誤視窗（`desktop.ShowMessage`）、程序會不會以非 0 結束。結果寫進 `.claude/docs/problems/go-supervisor-inbox-test-cancel.md`。確認不存在的話就照實記錄，然後只做 2.1。限時約 30 分鐘。
- [x] 1.2 [after: 1.1] 問題存在才做，落實 Requirement「Shutdown during startup is a clean exit」：區分「因結束要求而取消」和其他錯誤，前者不跳錯誤視窗、回 0、log 記為正常停止。驗證：決定性測試（延遲注入加上結束要求）修正前必紅、修正後必綠；另加「真正的啟動失敗仍會回報」的測試。
- [x] 1.3 落實 Requirement「Double-click starts the tray build」：擁有者在 Windows 11 空電腦點兩下 `telebrain-desktop.exe` 時，程序出現約 5 秒就消失，旁邊沒有 `logs`；從 PowerShell 啟動則正常。原因是 cobra 的 mousetrap：Windows 上程式由 Explorer 啟動時，cobra 會印出 `MousetrapHelpText`（「This is a command line tool…」），等 `MousetrapDisplayDuration`（5 秒）後結束；系統匣版沒有主控台，所以看不到這段訊息（`spf13/cobra` 的 `command_win.go`）。修法：在 `main.go` 把 `cobra.MousetrapHelpText` 設為空字串。驗證：單元測試確認 main 套件初始化後 `cobra.MousetrapHelpText == ""`，並確認測試在拿掉這行時會失敗；`make build-desktop` 成功。
- [x] 1.4 防呆：系統匣模式在 `openTrayLogs` 之前、以及 cobra 回傳錯誤時，都要用錯誤視窗（`desktop.ShowMessage`）顯示原因，不可以默默結束。驗證：單元測試以注入的方式讓解析啟動參數失敗，確認會呼叫顯示錯誤。

- [x] 1.5 `Test_Supervisor_Preflight_AbortsOnAForumWithoutRights` 偶發 `plain sends 0`：收件匣在問候之前就啟動，測試一看到收件匣啟動就檢查問候。改成等 sendMessage 出現後再檢查，並保留延遲注入（假收件匣啟動後多停 300ms）。同時掃過 `services/supervisor` 所有「看到某元件啟動就檢查問候或取消」的測試，同樣寫法一次改完並列出清單。驗證：每條的延遲重現在修正前必紅、修正後必綠，結果記進 `go-supervisor-inbox-test-cancel.md`。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.3, 1.4] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；有改 Go 程式時，契約測試第一到十一批以 Go 執行檔跑一次（`GOWORK=off`）。
