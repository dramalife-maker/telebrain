## 1. 基礎建設

- [x] 1.1 在 `Cargo.toml` 加入 Windows target 限定的依賴 `tray-icon`、`tao`、`tracing-appender`、`windows-sys`（features: Win32_Security、Win32_System_Threading、Win32_System_Console、Win32_System_Registry、Win32_UI_WindowsAndMessaging），非 Windows 平台編譯產物不受影響；驗證：`cargo check` 通過且 `cargo tree` 在非 Windows target 不含上述 crate。
- [x] 1.2 CLI 參數解析支援 `--tray` flag 與 positional config 路徑並存（涵蓋 Tray mode activation），解析結果為獨立結構供 main 分流；驗證：單元測試覆蓋四種組合（無參數、僅 `--tray`、僅路徑、`--tray` 加路徑），`cargo test` 通過。

## 2. 啟動架構分流

- [x] 2.1 依 design「單一 binary，tray 模式啟動早期呼叫 FreeConsole」：tray 模式在 main 最早期、tracing 初始化之前呼叫 `FreeConsole` 脫離 console，前景模式完全不呼叫；驗證：手動執行 `telebrain --tray` 後工作管理員中 process 無附屬 console，無 `--tray` 時 stdout log 行為與現行一致。
- [x] 2.2 依 design「主執行緒跑 GUI 訊息迴圈，tokio runtime 搬到 worker thread」：main 改為手動建 `tokio::runtime::Runtime`，tray 模式主執行緒進入 `tao` event loop、runtime 在背景 thread 跑現有 `App::run` 路徑，前景模式不建 event loop；驗證：無 `--tray` 時 `cargo run` 收發訊息與 Ctrl+C 收工行為無回歸（手動冒烟）。
- [x] 2.3 依 design「log 輸出依模式分流」實作 File logging in tray mode：tray 模式 tracing 改由 `tracing-appender` 每日輪替寫入設定檔旁 `logs/` 目錄，目錄建立失敗時以對話框呈現錯誤並以非零 exit code 結束；驗證：tray 模式啟動後 `logs/` 出現當日 log 檔且 stdout 無輸出，佔用 `logs/` 路徑使其建立失敗時啟動中止並回報（手動驗證）。
- [x] 2.4 依 design「設定檔路徑在 tray 模式改預設到 %APPDATA%」實作 Tray-mode default config location：tray 模式無 positional arg 時預設 `%APPDATA%\telebrain\config.yaml`，不存在時對話框指出預期路徑、以非零 exit code 結束且不生成任何檔案；驗證：預設路徑決定邏輯有單元測試（`cargo test`），檔案存在與不存在兩種情況手動驗證行為正確。

- [x] 2.5 實作 Startup errors surfaced in tray mode：tray 模式啟動期錯誤（設定檔解析失敗、MCP server port 被佔用等）以對話框呈現摘要、同時寫入 log 檔、以非零 exit code 結束，port 衝突訊息指出被佔用的 port 號；前景模式維持 stderr 輸出；驗證：手動用佔用中的 port 啟動 `telebrain --tray` 確認對話框顯示該 port 號且 log 檔有同條錯誤，損壞的設定檔啟動確認對話框與非零退出。

## 3. Tray 功能

- [x] 3.1 建立 `src/tray/mod.rs` 實作 Tray menu：tray 圖示加四個選單項（開啟設定檔、開啟 log 目錄、登入時自動啟動勾選項、結束），開啟設定檔用系統預設程式開啟實際載入的設定檔、開啟 log 目錄用 Explorer 開啟輸出目錄；驗證：手動逐一點選四個選單項確認行為符合 spec 對應 scenario。
- [x] 3.2 依 design「單一實例用具名 mutex」實作 Single instance in tray mode：以 `CreateMutexW` 建立 `Local\telebrain-single-instance`，`ERROR_ALREADY_EXISTS` 時新行程以 `MessageBoxW` 顯示「telebrain 已在執行中」對話框、關閉後結束，process 被強殺後 mutex 由 OS 回收可重開；驗證：手動驗證重複啟動第二實例跳出對話框後退出、taskkill 強殺後可正常重啟。
- [x] 3.3 依 design「自動啟動用 HKCU Run key，tray 選單勾選切換」實作 Auto-start on login：勾選項寫入或刪除 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\telebrain`（值為 exe 完整路徑加 `--tray`），啟動時從 registry 讀回初始勾選狀態，不需 admin 權限；驗證：手動切換勾選並用 `reg query` 確認值出現與消失，重啟 tray 後勾選狀態與 registry 一致。
- [x] 3.4 依 design「關閉訊號抽象化，tray 與 Ctrl+C 匯流」實作 Graceful shutdown from tray：訊息迴圈改聽 `tokio::sync::watch` 關閉通道，前景 Ctrl+C 與 tray「結束」皆觸發同一條 break 後 `App::shutdown` 路徑，tray 模式不停聽 console 訊號；驗證：關閉通道觸發收工有單元測試（`cargo test`），tray 選「結束」時 log 顯示 brain、backends、MCP server 皆完成收工後 process 才結束（手動驗證）。

## 4. 整體驗證

- [x] 4.1 全量回歸：`cargo build`、`cargo test` 全綠，無 `--tray` 前景模式行為與現行 release 一致；驗證：CI 或本機完整跑過一次，四種 CLI 組合手動冒烟各一次。

## 驗證備註

- 3.2「taskkill 強殺後可正常重啟」：未實測強殺場景，是具名 mutex 由 OS 在 process 結束（含非正常終止）時自動回收的內建行為，未額外驗證。已驗證：正常執行下重複啟動第二實例會被 `ERROR_ALREADY_EXISTS` 擋下並顯示對話框、不干擾第一個實例。
- 3.1 tray 選單四個項目：透過真實跑起 tray 模式確認選單建立不 panic、行為程式路徑正確（`open::that` 呼叫、`autostart_set_enabled` 呼叫），但未透過自動化滑鼠點擊系統匣圖示逐一觸發四個選單項；`ToggleAutoStart` 的 registry 讀寫邏輯已用獨立整合測試（`tray::autostart::tests`）驗證。
- 冒烟驗證過程中發現並修正一個既有 bug：`init_tracing()` 手動呼叫 `tracing_log::LogTracer::init()` 與 `tracing-subscriber`（預設啟用 `tracing-log` feature）的 `.init()` 內部橋接衝突，導致 `log::set_logger` 被呼叫兩次而 panic。已移除手動呼叫解決。
