## Why

`--tray` 模式目前遇到「設定跑不起來」（token 無效、port 衝突、設定檔缺失/損毀）時，只會跳一個 `MessageBoxW` 純文字對話框顯示設定頁網址，使用者要自己複製貼到瀏覽器才能打開 `/settings`。使用者明確表示不想要這種「跳出去用瀏覽器」的體驗，希望改用原生桌面視窗直接呈現，並且是為了替未來把 telebrain 擴充成更完整的桌面 app（不只是設定頁）先把殼打好。

## What Changes

- **BREAKING**：`--tray` 模式的視窗/選單/事件迴圈實作從 `tao` + `tray-icon` + `muda` 換成 Tauri v2，並改用 Tauri 的完整專案骨架（`tauri.conf.json` + Tauri CLI 打包），取代現有 `scripts/package.ps1` 手動呼叫 `cargo build --release` 再用 Inno Setup 打包的流程。
- 單一 process 架構不變：Tauri 的 `.setup()` hook 內生出現有的 brain／scheduler／Telegram polling／MCP server 這些 tokio task，不引入 sidecar 或第二個執行檔。
- 進入設定模式（config 缺失/損毀、port 衝突、token 無效等既有的 `run_setup_mode` 觸發條件）時，改為自動彈出並 focus 一個 Tauri 原生視窗，直接 navigate 到現有的 `http://127.0.0.1:<port>/settings`；不再跳 `MessageBoxW`。
- Tray 選單新增「開啟設定頁」項目，正常模式下（設定有效、完整服務已啟動）也能隨時手動打開同一個視窗，不用等到進入設定模式。
- Tray icon、選單四項（開啟設定檔／開啟 log 目錄／自動啟動勾選／結束）維持既有語意與行為，只是改用 Tauri 的 tray/menu API 重新實作。
- `src/settings/*`（`/settings` 頁面 HTML、`/settings/api/*`、驗證邏輯、same-origin 檢查、遮罩 token）完全不動——視窗只是換殼顯示同一個既有網頁，不改資料層或 API 邊界。
- 自動啟動（登入時 `--tray`）與單一實例保護（named mutex）維持自訂實作（`src/tray/autostart.rs`、`src/tray/mutex.rs` 的邏輯），不換成 Tauri 官方 plugin——避免同時引入框架換血 + plugin 生態圈適配兩種風險。
- 打包流程換成 Tauri CLI 的 bundler 產出 installer，取代 `installer/telebrain.iss`（Inno Setup）與 `scripts/package.ps1`。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `windows-tray-mode`：視窗/選單/事件迴圈框架從 tao 系列換成 Tauri；新增「設定模式自動彈出視窗」與「開啟設定頁」選單項目兩個行為；原本「設定模式錯誤一律跳對話框後以非零碼結束程式」的部分需求（config 解析錯誤、port 衝突）改為交給既有 `settings-web-ui` 的 setup-mode 機制處理（自動彈出視窗而非結束程式），刪除跟這個行為衝突的舊 scenario。

## Impact

- Affected specs: `windows-tray-mode`
- Affected code:
  - New:
    - `tauri.conf.json`
    - `desktop/dist/index.html`（Tauri bundler 要求的 `frontendDist` 佔位頁，實際視窗一律 navigate 到外部 loopback URL，不會顯示這個檔案的內容）
    - `src/tray/window.rs`
  - Modified:
    - `src/tray/mod.rs`
    - `src/main.rs`
    - `Cargo.toml`
    - `scripts/package.ps1`
  - Removed:
    - `installer/telebrain.iss`
