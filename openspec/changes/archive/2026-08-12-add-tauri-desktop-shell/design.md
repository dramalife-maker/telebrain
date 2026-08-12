## Context

`--tray` 模式目前由 `src/tray/mod.rs`（`tao::EventLoop` + `tray-icon` + `muda` 選單）、`src/tray/autostart.rs`（HKCU Run 機登錄檔）、`src/tray/mutex.rs`（named mutex 單一實例）組成，`main.rs` 的 `run_tray()` 在主執行緒跑事件迴圈、`supervise()`（tokio runtime，背景 thread）跑實際的 brain／scheduler／Telegram／MCP。兩邊透過 `TrayEventProxy`（`WorkerFailed`／`SetupMode` 兩種事件）跨執行緒通訊。

`settings-web-ui`（今天上線）已經讓 `supervise()` 在「設定缺失/損毀、port 衝突、（今天的修正後）執行期啟動失敗如 token 無效」這些情況下一律進 `run_setup_mode()`：綁一個 ephemeral port 只跑設定頁，不結束 process，並呼叫 `on_setup_mode(url, reason)`。目前 tray 這端收到這個 callback 只是跳 `MessageBoxW` 顯示網址文字，使用者要自己複製貼到瀏覽器。

使用者要求：不要瀏覽器，要原生視窗直接彈出；且明確選擇了把整個 tray 殼換成 Tauri v2（而非只加一個開瀏覽器的呼叫），因為之後想把 telebrain 擴充成更完整的桌面 app。

## Goals / Non-Goals

**Goals:**

- 設定模式觸發時，自動彈出並 focus 一個 Tauri 原生視窗，內容是現有 `/settings` 頁面，不需要使用者手動開瀏覽器。
- 正常模式下 tray 選單新增「開啟設定頁」，隨時可手動打開同一個視窗。
- 保留單一 process、單一執行檔架構；`src/settings/*` 的 API／驗證／同源檢查完全不動。
- Tray 選單既有四項（開啟設定檔／開啟 log 目錄／自動啟動勾選／結束）與既有語意不變，只換底層實作。
- 用 Tauri 官方 CLI／bundler 打包出 Windows installer，取代 Inno Setup 那條路。

**Non-Goals:**

- 不做 sidecar／雙 process 架構（討論時已排除，見 proposal）。
- 不現在就把 Tauri 前端資源化（不引入 JS 框架、不把 `/settings` 頁面的內容搬進 Tauri 自己的 `frontendDist`），視窗一律 navigate 到既有的 loopback URL；`src/settings` 的同源 CORS 邏輯不需要跟著改。
- 不把 `autostart.rs`／`mutex.rs` 換成 Tauri 官方 plugin（`tauri-plugin-autostart`／`tauri-plugin-single-instance`）——這兩塊現有實作已有測試、行為經過驗證，換 plugin 是獨立的技術債決策，留到之後有需要再評估。
- 不處理 macOS／Linux；`--tray` 現在就是 `#[cfg(windows)]`-only，這次不擴大平台範圍。
- 不在這次順便把 `windows-tray-mode` spec 裡跟本次無關的既有需求（tray 選單四項、單一實例、graceful shutdown、file logging）重寫內容，只更新跟殼／設定模式視窗直接相關的部分。

## Decisions

### 保持扁平目錄結構，不建立 `src-tauri/` 子資料夾

Tauri 官方 scaffold（`cargo create-tauri-app`）預設把 Rust 專案放在 `src-tauri/`、上層資料夾留給 JS 前端專案，因為多數 Tauri 專案是「既有前端 + 新加 Rust 殼」。telebrain 相反：全部邏輯本來就是這個 Rust crate，沒有獨立前端專案要隔離。維持 `Cargo.toml`／`src/` 在 repo 根目錄不動，`tauri.conf.json` 直接放在根目錄跟 `Cargo.toml` 同層——`tauri::generate_context!()` 這個 compile-time macro 是照 `CARGO_MANIFEST_DIR` 找 `tauri.conf.json`，不強制要 `src-tauri/` 這層。避免一次把全部既有原始碼路徑搬動造成的 diff 噪音跟 review 難度。

### `frontendDist` 用一個不會被實際顯示的靜態佔位頁

Tauri 的 `tauri.conf.json` 需要 `build.frontendDist` 指到一個目錄（bundler 打包用）。因為所有視窗內容都是 `WebviewUrl::External(...)` 導到既有的 loopback `/settings` URL，不需要真的有 bundled 前端頁面。新增 `desktop/dist/index.html`，內容只是一句「此頁不會被顯示」的靜態說明，純粹滿足 Tauri 設定檔的必填欄位與 bundler 打包需求。

### 視窗內容：navigate 到既有 `/settings`（不是 Tauri 自帶前端資源）

延續上面的 Non-Goal：`WebviewWindowBuilder::new(app, "settings", WebviewUrl::External(url.parse().unwrap()))`，`url` 是 `supervise()` 目前實際綁定的設定頁網址（setup mode 的 ephemeral URL，或正常模式的 `http://127.0.0.1:<port>/settings`）。`src/settings` 模組完全不用感知 Tauri 的存在。

### 用一個共享的「目前設定頁 URL」狀態，取代單次性的 `on_setup_mode` callback

現有 `on_setup_mode(url, reason)` 只在「進入設定模式那一刻」呼叫一次；但使用者要的「開啟設定頁」選單項目在**正常模式**也要能用，且 URL 會因為 apply 重建、setup↔normal 模式切換而改變。新增一個跨執行緒共享狀態（`Arc<std::sync::Mutex<Option<String>>>`，命名為目前設定頁 URL），由 `supervise()` 在兩個時機更新：
1. 進入 `run_setup_mode()` 時，寫入 ephemeral URL。
2. 正常模式「MCP server 就緒」（`wait_for_mcp_port` 成功之後）時，寫入 `http://127.0.0.1:<port>/settings`。

Tray 選單「開啟設定頁」跟設定模式自動彈出視窗，都讀這個共享狀態取得當下該 navigate 到哪個 URL，不再各自維護自己的一份。

### 視窗生命週期：每次顯示都重建，不長駐

因為 URL 可能在兩次顯示之間換掉（例如 apply 後 port 變了），"開啟設定頁"／自動彈出這兩個觸發點都採「若視窗已存在先關閉銷毀，再用當下最新 URL 建一個新的」，不做「隱藏後重複顯示同一個視窗」這種需要處理『視窗還留著舊 URL』邊界情況的快取邏輯。使用者體感上跟「每次都重新開一個分頁」一致。

### 打包：`cargo tauri` CLI（Rust 版），不引入 Node/npm

Tauri CLI 有兩種發行版：npm 套件 `@tauri-apps/cli`，或純 Rust `cargo install tauri-cli`。telebrain 目前整個 repo 沒有任何 Node 依賴，用 `cargo tauri build` 維持「這是一個 Rust 專案、不需要裝 Node」的既有假設。`build.rs` 需要新增 `tauri_build::build()` 呼叫；既有的 `winres` icon 嵌入邏輯要跟 Tauri 的 icon 設定（`tauri.conf.json` 的 `bundle.icon`，由 `tauri-build` 負責嵌入 resource）整合，二選一，避免兩邊都寫 icon resource 互相覆蓋——採用 Tauri 這邊，移除 `build.rs` 裡原本的 `winres` 呼叫。

### Windows bundle 格式：NSIS，per-user 安裝

Tauri 在 Windows 可產生 NSIS 或 WiX(MSI) 安裝檔。現有 Inno Setup 設定是 `PrivilegesRequired=lowest`（免 UAC，裝到 `%LOCALAPPDATA%`）。NSIS 支援 `installMode: "currentUser"`，跟現有行為對等；WiX/MSI 預設偏向 per-machine、要另外處理才能做到免 UAC。選 NSIS 以維持現有免系統管理員權限的安裝體驗。

### `autostart.rs` / `mutex.rs` / win32 fatal dialog 保留現況實作

這三塊不是「視窗殼」的一部分，是跟 Windows API 直接互動的獨立邏輯，且都已有測試（`tray::tests`、`tray::autostart::tests`）。只有 `TrayEventProxy::WorkerFailed`（背景 thread 遇到無法復原的錯誤、process 即將以非零碼結束）這個路徑，繼續用現有的 `show_message_box`（Win32 `MessageBoxW`）而不是 Tauri 視窗——這是「event loop 都快死了」的最後手段，用不依賴 Tauri runtime 是否還活著的裸 Win32 呼叫更穩妥。

## Implementation Contract

**行為**：
- `telebrain --tray` 啟動、且設定有效、完整服務啟動成功：跟現在一樣，不彈出任何視窗，只顯示 tray icon；tray 選單多一個「開啟設定頁」項目。
- 點擊「開啟設定頁」：不論目前是正常模式或設定模式，都彈出一個原生視窗，navigate 到目前共享狀態記錄的設定頁 URL，視窗取得焦點。
- 進入設定模式（`run_setup_mode` 被呼叫，不論觸發原因是設定缺失／損毀、port 衝突、或執行期啟動失敗）：不再呼叫 `show_message_box`，改成自動建立並顯示上述視窗，並且更新共享狀態的 URL 為這次的 ephemeral URL。
- 正常模式啟動成功（`wait_for_mcp_port` 之後）：更新共享狀態的 URL 為 `http://127.0.0.1:<port>/settings`，不彈出視窗（維持安靜啟動）。
- Tray 選單既有四項行為不變（開啟設定檔開檔案總管關聯程式、開啟 log 目錄、自動啟動勾選寫登錄檔、結束走既有 graceful shutdown 路徑）。
- 背景 thread 回報 `WorkerFailed`：跳 Win32 `MessageBoxW` 錯誤對話框，process 以非零碼結束——跟現在行為一致。

**介面/資料形狀**：
- 新增共享狀態型別，暫名 `SettingsUrlState`（`Arc<std::sync::Mutex<Option<String>>>` 或等效的 `tokio::sync::watch::Sender/Receiver<Option<String>>`），由 `supervise()` 持有寫入端，tray／視窗層持有讀取端。
- `src/tray/window.rs`（新檔）：封裝「關閉既有視窗（若存在）→ 用目前 URL 建一個新視窗並顯示、focus」這個函式，供「自動彈出」與「開啟設定頁」選單項目共用同一份邏輯。
- `tauri.conf.json`：`build.frontendDist` 指向 `desktop/dist`；`bundle.windows.nsis.installMode = "currentUser"`；`bundle.icon` 指向現有 `assets/icon.ico`；`app.windows` 設為空陣列（不預先定義視窗，一律程式建立）。

**失敗模式**：
- 視窗建立失敗（例如 WebView2 runtime 未安裝）：記錄到既有 log 檔（tray 模式的檔案 log），並用 `show_message_box` 顯示一次性錯誤訊息；不視為致命錯誤，process 不因此結束（tray icon、backend 仍正常運作，只是無法顯示設定頁）。
- 共享 URL 狀態在「服務還沒就緒」的極短暫窗口內為 `None`：「開啟設定頁」選單項目在這個狀態下應顯示為 disabled 或點擊後不動作，不應該用空字串／panic。

**驗收標準**：
- `cargo build --bin telebrain` 通過；`cargo test --lib` 全數通過（含既有 `tray::tests`、`tray::autostart::tests`、`settings::tests` 不因這次改動而壞掉、`settings::tests` 完全不用修改）。
- 手動驗證（沿用 `restart-telebrain` skill 描述的 psmux 流程）：拔掉/改壞 `config.yaml` 的 `chat.token` 後跑 `telebrain --tray`，設定視窗應在數秒內自動彈出，不出現任何 `MessageBoxW`。
- 手動驗證：設定正常時啟動 `telebrain --tray`，tray 選單能看到「開啟設定頁」，點擊後彈出視窗且內容跟正常模式的 `/settings` 頁一致（token 遮罩、既有欄位都在)。
- `cargo tauri build` 成功產出 NSIS installer 到 `dist/`，且能在乾淨 Windows 環境安裝、执行後 tray icon 正常出現。

**範圍邊界**：
- In scope：`src/tray/*` 改寫、`main.rs` 裡 `run_tray()` 與 `supervise()` 對 tray 層的通知介面、`Cargo.toml`／`build.rs`／打包腳本／`tauri.conf.json`。
- Out of scope：`src/settings/*`（API、驗證、同源檢查）、`src/chat`、`src/brain`、`src/scheduler`、`src/mcp` 內部邏輯本身；`windows-tray-mode` spec 裡跟這次無關的既有需求文字。

## Risks / Trade-offs

- **[風險] 舊版（Inno Setup）安裝跟新版（Tauri NSIS bundler）安裝不是同一套安裝機制，AppId／解除安裝登錄項目不相容** → 對已經裝過上一版 Inno installer 的機器（例如使用者測試用的空機）,直接裝這次的 Tauri installer **不會**自動覆蓋升級，會變成系統裡同時看到兩個「telebrain」解除安裝項目。緩解：這次改動上線後的第一份發行說明要明確提醒「先手動解除安裝舊版再裝新版」；`%APPDATA%\telebrain\config.yaml` 不受影響（兩種安裝機制都只在首次安裝時 seed、不覆蓋既有檔案），所以解除安裝舊版不會丟設定。
- **[風險] `build.rs` 的 `winres` 與 `tauri-build` 兩套 icon 嵌入機制可能互相干擾** → 實作時先確認移除 `winres` 呼叫後 icon 仍正確嵌入執行檔（工作列圖示、檔案總管圖示都要驗證），而不是假設 `tauri-build` 全部接手。
- **[風險] Tauri v2 的 tray/menu API 跟現有 `tray-icon`/`muda` 不是 1:1 對應** → 實作時逐項核對「四個選單項目＋checkable 自動啟動狀態」在 Tauri API 下能不能等價做到；若有行為差異（例如 icon 動態更新、選單刷新時機）要在 code review 時明確標出，不要默默改變既有語意。
- **[風險] 移除 `MessageBoxW` 作為設定模式的通知手段，換成視窗自動彈出，若視窗建立失敗（WebView2 缺失）使用者會完全看不到任何提示** → Implementation Contract 已定義「視窗建立失敗退回 `show_message_box`」這個 fallback，實作時不能省略。
