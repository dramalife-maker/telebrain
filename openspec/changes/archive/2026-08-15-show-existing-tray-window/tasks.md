## 1. 既有視窗顯示並聚焦

- [x] 1.1 寫失敗測試：`show_settings_window` 在 `get_webview_window` 得到既有窗時走 `show`、`unminimize`、`set_focus`，該分支不對既有窗 `close()` 再建（對應設計「既有視窗改為顯示並聚焦」與需求 Close button hides the window to the tray 的再開／左鍵情境）。驗證：該測試失敗
- [x] 1.2 實作既有窗路徑：顯示、還原最小化、聚焦後 return，不 `WebviewWindowBuilder::build()`。驗證：1.1 通過

## 2. URL 變更時對同一扇窗 navigate

- [x] 2.1 寫失敗測試：既有窗路徑含 `navigate`，目標 URL 來自 `parse_external_url`（對應設計「URL 變更時對同一扇窗 navigate」）。驗證：該測試失敗
- [x] 2.2 既有窗若目前 URL 與目標不同（或讀不到目前 URL）則 `navigate` 再到顯示／聚焦。驗證：2.1 通過

## 3. 無窗才新建並移除銷毀旗標

- [x] 3.1 無既有窗時仍走現有 `WebviewWindowBuilder` 與 CloseRequested hide（對應設計「僅在沒有既有視窗時新建」與需求 Close button hides the window to the tray 的標題列關閉情境）。驗證：既有「標題列關閉會藏窗」測試通過
- [x] 3.2 刪除 `ALLOW_DESTROY_ON_CLOSE` 與「程式重建可銷毀隱藏窗」測試（對應設計「移除允許銷毀旗標」）。驗證：`src/tray/window.rs` 不再含該旗標與該測試；tray window 模組測試通過

## 4. 手動確認再開不報 already exists

- [x] 4.1 開窗按標題列 X 後，左鍵 tray 或選「開啟視窗」：同一扇窗出現並聚焦，無「建立設定頁視窗失敗」且原因為 already exists。視窗已在前景再點一次：聚焦、不新建。驗證：手動走過隱藏再開與已可見再開兩條路徑
