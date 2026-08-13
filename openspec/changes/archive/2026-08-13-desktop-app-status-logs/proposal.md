## Why

桌面視窗現在只是設定頁。使用者裝完看不到服務有沒有在跑，看 log 還要開資料夾。設定 UI 就緒後，下一步是讓同一個視窗成為 app：狀態、紀錄、設定。

## What Changes

- 視窗改為 app 殼：左邊三個工具（狀態、紀錄、設定）；設定工具內沿用既有四分類
- 新增 `GET /api/status`：只區分設定模式／完整服務運行中，加上設定模式原因；不假裝有獨立的 Telegram／大腦心跳
- 新增 `GET /api/logs`：回傳當日 log 檔最後一段；前景模式沒有檔案時給提示
- **BREAKING**：tray 開窗與設定模式自動彈出改走 app 殼 URL（`/?view=status` 或 `/?view=settings`），不再只開 `/settings`
- tray「開啟設定頁」改為開啟視窗；正常模式預設狀態，setup／fresh install 預設設定
- `/settings` 仍可開、顯示設定工具，避免舊書籤失效

## Capabilities

### New Capabilities

- `desktop-app-shell`: 桌面視窗的 app 級導覽、狀態摘要、log 檢視、與 tray 開窗預設 view

### Modified Capabilities

- `windows-tray-mode`: 原生視窗改 navigate 到 app 殼；setup 自動彈出停在設定；正常模式 tray 開窗停在狀態
- `settings-web-ui`: 設定頁成為 app 殼裡的設定工具，四分類只在該工具內顯示

## Impact

- Affected specs: `desktop-app-shell`, `windows-tray-mode`, `settings-web-ui`
- Affected code:
  - New: （無獨立 crate；狀態／紀錄 API 掛進既有 settings router）
  - Modified: `src/settings/page.html`, `src/settings/handlers.rs`, `src/settings/state.rs`, `src/settings/mod.rs`, `src/settings/tests.rs`, `src/main.rs`, `src/tray/window.rs`, `src/tray/mod.rs`
  - Removed: （無）

