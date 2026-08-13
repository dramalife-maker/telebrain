## Why

設定與紀錄已在桌面視窗裡完成。tray 還留「開啟設定檔」「開啟 log 目錄」會把不懂 YAML／檔案總管的人趕出 app。左鍵點圖示目前只出選單，不像一般桌面常駐程式。

## What Changes

- **BREAKING**：tray 選單移除「開啟設定檔」與「開啟 log 目錄」；不再從選單用系統程式開 YAML 或 Explorer
- 選單只剩：開啟視窗、登入時自動啟動、結束
- 左鍵點 tray 圖示：執行與「開啟視窗」相同的動作（navigate 到當下共享的 app／設定頁 URL）
- 右鍵仍出選單；左鍵不再出選單（`show_menu_on_left_click(false)`）

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `windows-tray-mode`: tray 選單刪掉開檔／開目錄；左鍵點圖示開視窗

## Impact

- Affected specs: `windows-tray-mode`
- Affected code:
  - New: （無）
  - Modified: `src/tray/mod.rs`, `src/main.rs`
  - Removed: （無）

