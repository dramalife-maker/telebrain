## 1. 選單精簡

- [x] 1.1 寫失敗測試：`src/tray/mod.rs` 不含「開啟設定檔」「開啟 log 目錄」、`TrayAction::OpenConfig`、`TrayAction::OpenLogDir`；仍含「開啟視窗」（需求 Tray menu）。驗證：`cargo test` 中新增的 tray 選單斷言失敗
- [x] 1.2 刪除選單兩項與 `TrayAction` 變體，以及 `main.rs` 的 `OpenConfig`／`OpenLogDir` 分支（對應設計「選單只留三項」）。驗證：1.1 通過；`cargo test` 既有 `選單文案為開啟視窗` 仍過

## 2. 左鍵開窗

- [x] 2.1 寫失敗測試：`build_tray` 源碼含 `show_menu_on_left_click(false)` 與 `MouseButton::Left`（對應設計「左鍵開窗、右鍵出選單」）。驗證：該測試失敗
- [x] 2.2 接上 `on_tray_icon_event`：左鍵 Up 呼叫 `on_action(..., OpenSettings)`；`show_menu_on_left_click(false)`。驗證：2.1 通過；手動左鍵開窗、右鍵選單無開檔／開目錄、結束仍收工

