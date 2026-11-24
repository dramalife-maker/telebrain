## Why

Go 版目前只能以前景模式（`--console`）執行；使用者平常用的是 Rust 版的系統匣常駐（Tauri）。Go 版已直接提供控制台前端（`views/`），桌面殼的前置條件已經滿足。桌面殼不依賴尚未搬移的斜線指令、排程或收件匣，可以和契約測試第四批並行。

## What Changes

- `--tray` 旗標：以 Wails v3 在同一個行程啟動系統匣常駐模式；不帶旗標時維持現在的前景模式。
- 系統匣：章魚圖示，選單只有開啟視窗、登入時自動啟動（可勾選）、結束；左鍵開視窗，右鍵開選單。
- 視窗：Wails `WebviewWindow`（WebView2）載入 `http://127.0.0.1:<port>/?view=status`；按標題列關閉只隱藏，重開時沿用同一個視窗並聚焦，必要時導向目前網址。
- 單一實例：以具名 mutex 實作，行為照 `go-structure.md` 第 5 節，再次啟動時叫回既有視窗後結束。
- 結束：系統匣結束與前景 Ctrl+C 走同一條關閉流程（設逾時）。
- 系統匣模式的日誌寫到資料庫旁的 `logs/`，每日輪替；建立失敗時以對話框顯示錯誤並以非零碼結束。
- 進入 setup 模式時自動開啟並聚焦 `?view=settings`，不跳對話框、不結束。
- 預設資料庫：系統匣模式未指定路徑時用 `%APPDATA%\telebrain\telebrain.db`。
- 登入時自動啟動：寫入或移除 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\telebrain`（目前執行檔加 `--tray`），不需管理員權限。
- 桌面建置目標使用 `-ldflags "-H windowsgui"`。

## Non-Goals

- 安裝程式、WebView2 檢查與補裝、版本號來源（`go-structure.md` 第 5 節列為實作時再決定，另開規格）。
- 非 Windows 平台的系統匣。
- 與 Rust 版同時執行：兩者各用自己的資料庫與 port，不保證共存。

## Capabilities

### New Capabilities

- `go-desktop-shell`：Go 版系統匣常駐模式需與 Rust 版 `windows-tray-mode` 一致，單一實例改為叫回既有視窗。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-desktop-shell（新）
- Affected code（go-rewrite 分支）:
  - New: 桌面殼套件（依 go-structure 放置，例如 `services/desktop/` 或 `cmd/server` 下的 tray 子套件）、Windows 專用的 mutex／登錄機碼／日誌檔實作與測試、`Makefile` 桌面建置目標
  - Modified: `cmd/server`（`--tray` 旗標與啟動流程）、`go.mod`（Wails v3）、`AGENTS.md`
  - Removed: none
