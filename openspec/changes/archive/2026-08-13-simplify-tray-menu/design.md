## Context

tray 選單現有：開啟設定檔、開啟 log 目錄、開啟視窗、登入時自動啟動、結束。`TrayAction::OpenSettings` 已用獨立 thread 呼叫 `show_settings_window_or_report`，讀共享 URL（setup 為 `/?view=settings`，正常模式為 `/?view=status`；`desktop-app-status-logs` 已落地）。本 change 不改 URL，只改選單與點擊。Tauri 預設左鍵也出選單。

## Goals / Non-Goals

**Goals:**

- 選單不再出現開 YAML、開 log 資料夾
- 左鍵點圖示開啟與「開啟視窗」相同的原生視窗
- 右鍵出精簡選單

**Non-Goals:**

- 不改視窗 URL、標題、app 殼（那是 `desktop-app-status-logs`）
- 不刪 file logging；只是不再從 tray 開資料夾
- 不刪 `open` crate（若僅此兩處使用可順便移依賴，不是目標）
- 不做雙擊／中鍵特別行為
- 不改 autostart、單一實例、結束收工

## Decisions

### 選單只留三項

`build_tray` 只建立「開啟視窗」「登入時自動啟動」「結束」。刪 `TrayAction::OpenConfig`、`OpenLogDir` 與 `main.rs` 對應分支。測試用 `include_str!` 斷言源碼不含「開啟設定檔」「開啟 log 目錄」。

### 左鍵開窗、右鍵出選單

`TrayIconBuilder::show_menu_on_left_click(false)`。`on_tray_icon_event` 在 `TrayIconEvent::Click { button: MouseButton::Left, button_state: MouseButtonState::Up, .. }` 時呼叫與選單「開啟視窗」同一條 `on_action(..., TrayAction::OpenSettings)`。仍由呼叫端（main）在獨立 thread 建窗，避免 WebView2 deadlock。DoubleClick 不另處理；若 OS 再送一次 Click Up，視窗重建是既有生命週期，可接受。

## Implementation Contract

**行為**

- 右鍵 tray：選單為開啟視窗、登入時自動啟動、結束，無開檔／開目錄。
- 左鍵放開：開啟當下共享 URL 的原生視窗並 focus；URL 尚未就緒則不開窗（與現在選單行為相同）。
- 選單「開啟視窗」行為不變。

**介面**

- `TrayAction` 變體：`OpenSettings`、`ToggleAutoStart`、`Exit`。
- `build_tray` 仍回傳 `TrayIcon`，簽名不變。

**失敗模式**

- 建窗失敗：既有 `show_settings_window_or_report`（log + 一次對話框，process 不停）。
- 左鍵時 URL 尚未寫入：靜默不開窗。

**驗收方式**

- 單元測試：`mod.rs` 源碼含 `show_menu_on_left_click(false)`、`MouseButton::Left`、`開啟視窗`；不含 `開啟設定檔`、`開啟 log 目錄`、`TrayAction::OpenConfig`。
- 手動：左鍵開窗、右鍵選單三項、結束仍 graceful shutdown。

**範圍邊界**

- In scope：`src/tray/mod.rs` 選單與 tray click、`src/main.rs` 刪開檔／開目錄分支、測試。
- Out of scope：app 殼、log 檢視 API、打包、autostart 實作。

## Risks / Trade-offs

- [風險] Windows 使用者習慣左鍵出選單 → 右鍵仍有完整選單；tooltip 仍是 telebrain。
- [風險] `build_tray` 與已落地的 app 殼共用同一函式 → 只刪選單項與加 click handler，不改 URL 組裝。
- [風險] Click 與 DoubleClick 連續觸發造成閃爍重建 → 接受既有「每次顯示都重建」策略。

## Migration Plan

無需資料遷移。進階使用者改從設定頁或紀錄工具操作；YAML 仍可在 `%APPDATA%\telebrain\` 手動開，只是 tray 不再提供。

## Open Questions

（無）

