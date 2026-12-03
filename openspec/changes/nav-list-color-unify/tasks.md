## 1. 實作

- [x] 1.1 依 proposal「What Changes」把收件匣 `#inbox-nav`、設定 `nav.side`、自動化 `#automation-side` 改成情境的灰底清單樣式（背景 `--nav`、項目透明無左線、圓角 6px、左右內縮 8px、hover `--nav-hover`、選中 `--surface` 白底粗體），自動化排程清單 `#schedule-nav` 不變；CHANGELOG 一句白話。驗證：`scripts/test-views.cjs` 新增情境量測三欄背景、選中項目背景與無左線、情境欄與 `#schedule-nav` 不變，全部通過；截圖三頁（1874×930、390 寬）確認內縮與對比。

## 2. 擁有者驗收

- [ ] 2.1 [after: 1.1] 重啟後擁有者看收件匣、自動化、情境、設定四頁左欄，配色與選中樣式一致。
