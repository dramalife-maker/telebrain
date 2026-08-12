## 1. 打包骨架與相依套件

- [x] 1.1 在 Cargo.toml 新增 tauri v2 及 tauri-build 相依套件，並在 repo 根目錄新增 tauri.conf.json，套用設計決策「保持扁平目錄結構，不建立 `src-tauri/` 子資料夾」；設定 `build.frontendDist` 指向新增的 desktop/dist 靜態佔位頁，套用設計決策「`frontendDist` 用一個不會被實際顯示的靜態佔位頁」（desktop/dist/index.html 只放一句「此頁不會被實際顯示」的說明文字）；驗證：`cargo build --bin telebrain` 成功，`cargo tauri info` 不報設定錯誤。
- [x] 1.2 在 build.rs 新增 `tauri_build::build()` 呼叫並移除既有 winres icon 嵌入呼叫，tauri.conf.json 的 `bundle.icon` 指向 assets/icon.ico；驗證：build 後執行檔在工作列與檔案總管都正確顯示既有 octopus 圖示（手動比對）。
- [x] 1.3 套用設計決策「Windows bundle 格式：NSIS，per-user 安裝」：在 tauri.conf.json 設定 `bundle.windows.nsis.installMode` 為 `currentUser`（比照現有 Inno Setup 的 `PrivilegesRequired=lowest`），`app.windows` 設為空陣列（不預先定義視窗，一律由程式建立）；驗證：`cargo tauri build` 產出的 NSIS installer 安裝過程不觸發 UAC 提示。
- [x] 1.4 套用設計決策「打包：`cargo tauri` CLI（Rust 版），不引入 Node/npm」：改寫 scripts/package.ps1，用 `cargo install tauri-cli` 取代 Inno Setup 呼叫來產出 installer，並沿用既有邏輯把 `target/release/telebrain.exe` 連同 config.example.yaml 打包成 portable zip；移除 installer/telebrain.iss；驗證：`powershell scripts/package.ps1` 執行完畢後 dist/ 下同時出現 NSIS installer 與 portable zip 兩個檔案。

## 2. 目前設定頁 URL 共享狀態

- [x] 2.1 套用設計決策「用一個共享的「目前設定頁 URL」狀態，取代單次性的 `on_setup_mode` callback」：新增一個跨執行緒共享的 `Arc<std::sync::Mutex<Option<String>>>`，由 supervise() 在兩個時機寫入：進入 `run_setup_mode()` 時寫入該次的 ephemeral URL、正常模式 MCP server 就緒後寫入 `http://127.0.0.1:<port>/settings`；驗證：新增單元測試覆蓋這兩個寫入時機，確認狀態值符合預期。

## 3. 視窗模組

- [x] 3.1 新增 src/tray/window.rs，套用設計決策「視窗生命週期：每次顯示都重建，不長駐」：若既有設定視窗存在先關閉銷毀，再用目前設定頁 URL 建立一個新的 Tauri WebviewWindow 並顯示、取得焦點；套用設計決策「視窗內容：navigate 到既有 `/settings`（不是 Tauri 自帶前端資源）」（`WebviewUrl::External`）；驗證：手動啟動 `telebrain --tray` 後連續兩次觸發「開啟設定頁」，確認畫面內容都是最新的目前 URL，不是舊視窗殘留。
- [x] 3.2 實作視窗建立失敗（例如 WebView2 runtime 未安裝）時的 fallback：記錄到既有 tray 模式的檔案 log，並呼叫既有 `show_message_box` 顯示一次性錯誤訊息，不視為致命錯誤、process 不因此結束；驗證：新增單元測試或手動驗證覆蓋這個 fallback 路徑不會 panic 且 process 存活。

## 4. Tray 選單與事件迴圈換血

- [x] 4.1 把 src/tray/mod.rs 的事件迴圈與 tray icon 建立邏輯從 `tao::EventLoop` + `tray-icon` 換成 Tauri v2 的 tray API（`tauri::tray::TrayIconBuilder`），選單四項（開啟設定檔、開啟 log 目錄、自動啟動勾選、結束）行為與既有語意保持一致；驗證：既有 `tray::tests` 全數通過且不需修改測試斷言內容。
- [x] 4.2 依照 Tray menu 需求，在 tray 選單新增「開啟設定頁」項目，點擊時不論目前是正常模式或設定模式都呼叫 3.1 的視窗模組函式；驗證：手動測試在正常模式與設定模式下點擊「開啟設定頁」都能正確彈出視窗並取得焦點。
- [x] 4.3 套用設計決策「`autostart.rs` / `mutex.rs` / win32 fatal dialog 保留現況實作」：src/tray/autostart.rs 與 src/tray/mutex.rs 現有實作不變（不換成 Tauri 官方 plugin），只調整必要的呼叫端接線以配合新的事件迴圈；驗證：既有 `tray::autostart::tests` 全數通過。

## 5. 設定模式自動彈出與 main.rs 整合

- [x] 5.1 修改 main.rs 的 `run_tray()`／`supervise()` 對 tray 層的通知介面：移除進入設定模式時呼叫 `show_message_box` 的路徑，改為呼叫 3.1 的視窗模組函式自動彈出並 focus 視窗，涵蓋 Startup errors surfaced in tray mode 需求描述的三種觸發原因（設定缺失/損毀、port 衝突、執行期啟動失敗如 token 無效）；驗證：依照 restart-telebrain skill 描述的 psmux 流程，改壞 config.yaml 的 chat.token 後啟動 `telebrain --tray`，數秒內自動彈出設定視窗且不出現任何 MessageBoxW。
- [x] 5.2 依照 Tray-mode default config location 需求，修正 tray-mode 預設設定檔路徑在檔案不存在時的行為：改為進入 setup mode 並自動彈出設定視窗，不再顯示錯誤對話框後以非零碼結束、也不產生設定檔；驗證：手動刪除 `%APPDATA%\telebrain\config.yaml` 後啟動 `telebrain --tray`，確認自動彈出視窗而非結束程式。
- [x] 5.3 保留 `TrayEventProxy::WorkerFailed` 這條路徑繼續使用 win32 `show_message_box`（`MessageBoxW`）顯示錯誤並以非零碼結束 process，不改用 Tauri 視窗；驗證：新增或確認既有測試涵蓋 `WorkerFailed` 路徑行為不變。

## 6. 迴歸驗證

- [x] 6.1 執行 `cargo test --lib` 確認全數測試通過，包含 `tray::tests`、`tray::autostart::tests`、`settings::tests` 完全不需修改即可通過（settings 模組不受這次改動影響）；驗證：`cargo test --lib` 輸出 0 failed。
- [x] 6.2 依照 restart-telebrain skill 描述的 psmux 流程，在本機正式跑的 telebrain session 上完成一次完整重啟驗證，確認正常模式啟動後 tray icon 正常出現、「開啟設定頁」選單項目可用、且不影響既有排程/Telegram/MCP 功能；驗證：psmux capture-pane 看到 `MCP server 就緒` 與 `大腦就緒`，且手動點擊「開啟設定頁」成功彈出視窗。
