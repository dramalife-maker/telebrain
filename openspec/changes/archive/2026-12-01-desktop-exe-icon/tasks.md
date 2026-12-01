## 1. 實作

- [x] 1.1 落實 Requirement「Executables carry the telebrain icon」：
  - 用 `go-winres`（以 `go run` 釘版本，不要求另外安裝）或同等工具，從 `assets/icon.ico` 產生 root package 的 `.syso`，含版本資訊（產品名稱 telebrain、檔案版本取自 `VERSION`）。產生步驟接進 `make build-desktop` 與 `make build`；`.syso` 是建置產物，不進版控（`.gitignore`）。若選擇 commit `.syso`，回報 pm1 理由。
  - `git archive` 乾淨副本（沒有 `.git`）照 restart-telebrain skill 的方式建置也要帶圖示。
  - 確認 Wails 視窗的標題列、工作列、Alt+Tab 用的是 exe 的圖示資源（Wails 在 Windows 以資源 id 載入圖示，確認 id 是否需要對齊）；不是的話在視窗選項補上。
  驗證：單元或建置測試讀回 exe 的圖示資源與版本資訊（例如用 `go-winres extract` 或 Windows API）；`make test`／`make build` 在非 Windows 環境不受影響（若有）。pm2 驗收時實際看檔案總管圖示與開窗後的工作列圖示。
  - spectra-exclude: go-desktop-shell / Window and taskbar icon | 要開真的系統匣視窗才觀察得到（單一實例會叫到正式實例），自動測試只能驗圖示資源 id 3；2026-12-01 用改過單一實例名稱的暫存建置實測標題列與大圖示
- [x] 1.2 README、AGENTS.md 的建置說明補上圖示資源的產生方式。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make build`、`make build-desktop`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試一輪全綠（`GOWORK=off`）；用 `git archive` 乾淨副本建置一次確認帶圖示。
