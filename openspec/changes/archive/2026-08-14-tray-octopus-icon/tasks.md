## 1. Tray 用預設圖示

- [x] 1.1 寫失敗測試：`src/tray/mod.rs` 含 `default_window_icon`，不含 `placeholder_icon` 與純色 `0x2b, 0x6c, 0xb0`（對應設計「用 default_window_icon，不 include_bytes」「刪除 placeholder_icon」與需求 Tray icon matches the application icon）。驗證：該測試失敗
- [x] 1.2 `build_tray` 改用 `app.default_window_icon()`；缺 icon 時回 Err、不建 placeholder。驗證：1.1 通過；手動 tray 通知區為章魚圖

