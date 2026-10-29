## 1. 桌面與瀏覽器共用入口

- [x] 1.1 完成 Open shared control panel in browser，沿用共用 loopback 服務與瀏覽器入口設計；兩個系統匣入口使用同一 SettingsUrl，未就緒及啟動失敗有訊息，透過 cargo test tray 及 main dispatch 檢查驗證。

## 2. 共用介面

- [x] 2.1 完成 Accessible responsive control panel 與響應式導覽與設定分組；保留八項工具及首次設定，以 Playwright 驗證 390/800/1280 視窗、空白資料與可辨識表單，並人工檢視截圖。
- [x] 2.2 [after: 2.1] 完成 Observable settings state 與設定變更狀態與操作保護；以 Playwright 驗證儲存、套用順序、網路及驗證失敗、編輯期間儲存、重複提交與離開提醒。
- [x] 2.3 [after: 2.2] 完成 Keyboard accessible schedule drawer，開啟聚焦、Tab 限制與關閉返回；以 Playwright 驗證 Escape、Tab 及未儲存確認。

## 3. 驗證與使用說明

- [x] 3.1 [after: 1.1, 2.3] README 說明同一程式的桌面及瀏覽器入口、loopback 範圍、關閉視窗與結束服務差別；執行 cargo test、瀏覽器回歸與 Impeccable detect，記錄限制。
