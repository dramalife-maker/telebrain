## Why

目前介面在窄視窗下溢出，設定儲存與套用狀態不明確，Inbox 設定過度集中。操作者希望桌面視窗及瀏覽器使用同一個程式與介面。

## What Changes

- 保留既有深色介面與八項主要工具，改善導覽、設定分組、可存取性與窄視窗排版。
- 顯示設定未儲存、已儲存待套用及操作中狀態，離開頁面保護未儲存內容。
- 系統匣提供「在瀏覽器開啟」，使用目前實際服務網址，與桌面視窗共用 listener、API 及資料。
- 改善空白狀態、讀取失敗提示與欄位文案。

## Capabilities

### New Capabilities

- `control-panel-usability`: 共用介面的響應式導覽、設定變更狀態、表單分組與可存取性。
- `browser-launch`: 從系統匣開啟相同本機服務的瀏覽器入口。

### Modified Capabilities

## Impact

src/settings/page.html、src/tray/mod.rs、src/main.rs、README.md，以及相關測試。不新增前端建置步驟或 runtime，不變更 HTTP API、SQLite schema、服務綁定位址。
