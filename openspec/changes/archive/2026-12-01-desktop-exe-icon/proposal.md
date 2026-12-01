## Why

擁有者 2026-12-01 發現 telebrain 沒有 icon（顯示 Windows 預設的視窗圖示）。`assets/icon.ico` 目前只用在系統匣（`services/desktop/shell_windows.go` 的 `tray.SetIcon`）。檔案總管的 exe 圖示、工作列與 Alt+Tab 的視窗圖示來自 exe 內嵌的 Windows 圖示資源；`make build-desktop` 直接用 `go build`，沒有產生這個資源（`wails build` 才會自動做），所以 exe 沒有圖示。

## What Changes

- 建置時把 `assets/icon.ico` 編成 Windows 資源（`.syso`），讓 `telebrain-desktop.exe` 與 `telebrain.exe` 都帶圖示；同一份資源帶上版本資訊（產品名稱 telebrain、檔案版本取自建置版號）。
- `make build-desktop`、`make build`，以及 pm2 用的 `git archive` 乾淨副本建置（沒有 `.git`，以 `VERSION=` 帶版號）都要產生帶圖示的 exe。
- 確認 Wails 視窗（工作列、Alt+Tab、視窗左上角）用的是這個圖示；不是的話在視窗選項補上。

## Non-Goals

- 換圖示設計、安裝程式、程式碼簽章。

## Impact

- 影響規格：`go-desktop-shell`。
- 影響程式：`Makefile`、新增資源設定檔（例如 `winres/`）、可能 `services/desktop`、`.gitignore`、README／AGENTS.md 建置說明。
