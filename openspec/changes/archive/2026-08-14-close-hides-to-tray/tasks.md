## 1. X 藏窗

- [x] 1.1 寫失敗測試：`src/tray/window.rs` 含 `CloseRequested`、`prevent_close`、`hide()`（對應設計「CloseRequested 時 prevent_close 並 hide」與需求 Close button hides the window to the tray）。驗證：該測試失敗
- [x] 1.2 建窗後掛 CloseRequested：使用者關閉走 prevent_close + hide，不 `exit`。驗證：1.1 通過

## 2. 程式重建仍能銷窗

- [x] 2.1 寫失敗測試並實作：`show_settings_window` 在對既有（含隱藏）視窗呼叫 `close()` 前標記允許銷毀，該次 CloseRequested 不 hide，以便依當下 URL 重建（對應設計「再次開啟仍重建」）。驗證：源碼測試涵蓋允許銷毀；手動 X 後再開窗看得到當下頁面
- [x] 2.2 確認 `ExitRequested` 在 `code.is_none()` 時仍 `prevent_exit`（對應設計「ExitRequested prevent_exit 保留」）；tray 結束仍 `exit(0)`。驗證：`src/main.rs` 仍有該分支；手動 tray 結束 process 會停

