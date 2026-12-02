## 1. 實作

- [x] 1.1 落實 Requirement「App icon is generated from versioned sources」：把 `openspec/changes/bubble-app-icon/source/icon.svg`、`icon-small.svg` 放到 `assets/`；寫可重跑的產生步驟（腳本或 make 目標，Windows 可用；例如用 repo 已有的 Playwright／Chromium 把 SVG 轉 PNG，再用 Go 組 `.ico`），輸出 9 個尺寸的 `assets/icon.ico`（≤24 px 用 small）；`assets/new.png` 換成新圖 256 px PNG 或移除。可微調線條對齊像素，造型與配色要和 `source/blue.png` 的 A2 一致。驗證：測試讀 `assets/icon.ico` 確認 9 個尺寸；`assets/assets_test.go` 照常通過；附 16、32、256 px 的輸出截圖在回報裡。
  - spectra-exclude: go-desktop-shell / Built executable shows the bubble icon | 要開真的系統匣視窗才看得到工作列、標題列與檔案總管的顯示（單一實例會叫到正式實例）；自動測試只能驗 exe 的圖示資源與 icon.ico 的影像相同（winres_windows_test.go）。2026-12-02 用改過單一實例名稱的暫存建置實測，檔案總管、標題列與工作列大圖示都是泡泡寶寶
- [x] 1.2 README／AGENTS.md 有提到圖示或產生方式的地方同步。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make build`、`make build-desktop`、`make test`、`make linter` 通過；pm2 驗收時重建重啟，實際看檔案總管、工作列、標題列、系統匣都是新圖示。
