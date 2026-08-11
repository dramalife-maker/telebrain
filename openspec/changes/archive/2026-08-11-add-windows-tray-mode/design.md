## Context

telebrain 目前是純 console 程式：`src/main.rs` 用第一個 positional arg 當 config 路徑（預設 `config.yaml`），tracing 寫 stdout，收工靠訊息迴圈裡的 Ctrl+C 分支 break 後呼叫 `App::shutdown`（收 brain、收 backends）。要發佈給一般 Windows 使用者，需要不收視窗就消失的常駐型態，退出語意由使用者從 tray 選單明確觸發。

## Goals / Non-Goals

**Goals:**

- `--tray` flag 啟動 Windows 系統匣常駐模式；不帶 flag 行為完全不變
- tray 選單：開啟設定檔、開啟 log 目錄、登入時自動啟動（勾選項）、結束
- tray 模式單一實例、無 console 視窗、log 寫檔
- tray「結束」與 Ctrl+C 走同一條 graceful shutdown 路徑

**Non-Goals:**

- 不做 Windows Service / SCM
- 不做 MSI 安裝包、cargo-dist 管線、自動更新（另立 change）
- 不做 macOS / Linux tray
- 不做首次設定精靈；設定檔不存在時只報錯不自動生成

## Decisions

### 單一 binary，tray 模式啟動早期呼叫 FreeConsole

維持 console subsystem 編譯，`--tray` 時在 main 最早期呼叫 Win32 `FreeConsole` 脫離 console，再切 log 到檔案。

- 否決 `windows_subsystem = "windows"`：compile-time 決定，會讓 `cargo run` 開發時完全看不到 log，違反「開發體驗不變」。
- 否決雙 binary（console 版 + GUI 版）：發佈與安裝包都要多帶一個 artifact，後續 cargo-dist 複雜度翻倍。
- 代價：從 Explorer 雙擊啟動會有一瞬間 console 視窗閃現，可接受；安裝包階段可用捷徑的 minimized 啟動再壓低存在感。

### 主執行緒跑 GUI 訊息迴圈，tokio runtime 搬到 worker thread

tray 用 `tray-icon` crate + `tao` 的 `EventLoop`。Windows 上 GUI 訊息迴圈必須在主執行緒跑到 process 結束，與 tokio 的 main 衝突，所以放棄 `tokio::main` 巨集：main 改成手動建 `tokio::runtime::Runtime` 在背景 thread 跑現有 `App::run` 路徑，主執行緒進 `tao` event loop。

- 前景模式（無 `--tray`）不建 event loop，直接在 main 的 runtime 跑完，行為與現在一致。

### 單一實例用具名 mutex

進入 tray 模式後建立具名 mutex（`windows-sys` 的 `CreateMutexW`，名稱含 `Local\` 前綴限定 session 內唯一）；`GetLastError` 回 `ERROR_ALREADY_EXISTS` 時，新行程顯示「telebrain 已在執行中」對話框（`MessageBoxW`），使用者關閉後結束。不用 lock file：process 被強殺時 mutex 會由 OS 回收，lock file 不會。

- 重複啟動不喚醒既有實例；只做對話框提示，不做行程間通訊，第一版刻意簡單。

### 關閉訊號抽象化，tray 與 Ctrl+C 匯流

訊息迴圈目前只聽 Ctrl+C。改成聽一個 `tokio::sync::watch` 關閉通道：前景模式由 Ctrl+C 分支觸發，tray 模式由選單「結束」從 GUI thread 送出。兩者送出後都走既有的 break → `App::shutdown` 路徑，收工邏輯不複製。tray 模式的訊息迴圈同時停聽 Ctrl+C（沒有 console 可收）。

### log 輸出依模式分流

前景模式維持 tracing 寫 stdout；tray 模式改用 `tracing-appender` 的 rolling file appender，輸出到設定檔所在目錄下的 `logs/` 子目錄，每日輪替。tray 選單「開啟 log 目錄」用 `explorer` 開該目錄。

### 設定檔路徑在 tray 模式改預設到 %APPDATA%

雙擊啟動的 cwd 不可預期，cwd 相對的 `config.yaml` 預設在 tray 模式沒有意義。tray 模式預設改為 `%APPDATA%\telebrain\config.yaml`；positional arg 仍優先。設定檔不存在時顯示錯誤對話框（指出預期路徑）後結束，不自動生成——生成範本設定是安裝包 change 的範圍。

### 自動啟動用 HKCU Run key，tray 選單勾選切換

寫 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 的 `telebrain` 值，內容為目前 exe 完整路徑加 `--tray`。per-user 不需 admin。選單 checkbox 狀態在啟動時從 registry 讀回，切換即寫入／刪除該值。

## Implementation Contract

**行為**

- `telebrain`（無 flag）：行為與現行完全一致，stdout log、Ctrl+C 收工。
- `telebrain --tray`：無 console 視窗，系統匣出現圖示；log 寫入設定檔旁的 `logs/`；已有實例時新行程靜默結束；選「結束」後 brain session、Telegram polling、MCP server 都完成 graceful shutdown 才退出。
- `telebrain --tray <config 路徑>`：positional arg 優先於 %APPDATA% 預設。
- 選單「開啟設定檔」：用系統預設程式開啟實際載入的設定檔；「開啟 log 目錄」：開啟 logs 目錄；「登入時自動啟動」：勾選狀態與 HKCU Run key 雙向同步。

**介面**

- CLI：`--tray` flag（可與 positional config 路徑並存）。
- Registry：`HKCU\Software\Microsoft\Windows\CurrentVersion\Run\telebrain`。
- Mutex 名稱：`Local\telebrain-single-instance`。
- 關閉通道：`watch` channel，tray「結束」與前景 Ctrl+C 皆觸發同一收工路徑。

**失敗模式**

- 單一實例已存在：新行程顯示「telebrain 已在執行中」對話框，關閉後結束；不喚醒既有實例。
- tray 模式設定檔不存在：對話框顯示預期路徑後結束，exit code 非零。
- log 目錄無法建立：啟動失敗並回報錯誤（tray 模式以對話框呈現）。
- 啟動期錯誤（含 MCP server port 被佔用、設定檔解析失敗）：tray 模式以對話框呈現錯誤摘要並以非零 exit code 結束，錯誤同時落入 log 檔；前景模式維持 stderr 輸出。port 衝突訊息須指出被佔用的 port 號。

**驗收方式**

- 手動驗證（GUI 行為）：上述四種啟動組合逐一執行確認；自動啟動勾選後檢查 registry 值出現／消失。
- 單元測試可涵蓋：CLI 參數解析（`--tray` 與 positional 組合）、設定檔預設路徑決定邏輯、關閉通道觸發收工。
- `cargo build` 與現有測試在無 `--tray` 路徑不得有行為回歸。

**範圍邊界**

- In scope：`src/tray/mod.rs` 新模組、`src/main.rs` 啟動分流與關閉通道、`Cargo.toml` Windows 目標依賴。
- Out of scope：安裝包、發佈管線、首次設定生成、非 Windows 平台、Windows Service。

## Risks / Trade-offs

- FreeConsole 前已寫出的 stdout 訊息會遺失 → FreeConsole 是 main 的第一個動作，tracing 初始化在分流之後。
- tao event loop 與 tokio runtime 分屬不同 thread，shutdown 順序錯誤會在結束時卡住 → 關閉流程固定為：選單觸發 → watch 通道 → `App::run` 返回 → `App::shutdown` 完成 → 通知 event loop 退出。
- 第三方 crate（tray-icon、tao、tracing-appender、windows-sys）是新的依賴面 → 全部限定在 Windows target，其餘平台編譯產物不受影響。
- Explorer 雙擊啟動 console 閃現 → 接受；安裝包階段以捷徑設定緩解。
