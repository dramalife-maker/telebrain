## Why

五號在 `supervisor-test-and-provider-save` 觀察到：啟動途中被取消時，例如問候或 `getMe` 還在傳送，`Run` 會回傳錯誤，而不是 nil。系統匣模式下，伺服器在擁有者沒有按「結束」時停止，會被當成意外停止，並跳出錯誤視窗（`cmd/server/tray_windows.go` 的 `start`）。如果擁有者在啟動途中按「結束」，或 Windows 登出、關機時，可能會多跳一個錯誤視窗，或者記錄成失敗。紀錄見 `.claude/docs/problems/go-supervisor-inbox-test-cancel.md` 的「後續候選」。

## What Changes

- 先確認：系統匣的「結束」、Ctrl+C、Windows 關機，在啟動途中觸發時，會不會跳錯誤視窗，或讓程序以非 0 結束。
- 確認會發生的話，改成把「關機造成的 context 取消」視為正常結束：不跳錯誤視窗、程序回 0、log 記成正常停止。其他真正的錯誤照舊回報。

## Impact

- 影響規格：`go-desktop-shell`。
- 影響程式：`services/supervisor`、`cmd/server`（系統匣與前景模式的結束處理）。
