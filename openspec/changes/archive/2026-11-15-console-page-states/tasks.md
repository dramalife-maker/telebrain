## 1. 共用模組

- [x] 1.1 新增 `src/static/js/shell/page-state.js`：`withToolLoading(tool, loadFn)`（300ms 延遲顯示原生 `<progress aria-label="載入中">`＋`載入中…`、reduced-motion 時放慢）、`showToolError(tool, reason, retryFn)`／`clearToolError(tool)`（`role="alert"` 區塊與 `重試`，保留舊內容）；`index.html` 在 `shell/status.js` 之前載入並為六個工具加狀態容器。驗證：`scripts/test-control-panel.cjs` 以排程頁測試「Tool loading state」的 Slow load shows the indicator 與 Fast load shows nothing。

## 2. 套用到各工具

- [x] 2.1 [after: 1.1] 實作「Tool load failure with retry」：`nav.js` 的 `showTool` 以 `withToolLoading` 包裝六個工具的載入，`status.js` 的 `toolLoadFailure` 改呼叫 `showToolError` 並帶入該工具的重試函式，工具名稱依規格。驗證：測試 Retry after failure（排程）以及總覽、收件匣、設定各一例失敗後重試成功；既有讀取失敗測試若斷言舊文字 `再切換頁面重試`，依規格改為新文字（規格變更所致）。

## 3. 連線橫幅

- [x] 3.1 [after: 2.1] 實作「Service unreachable banner」：`status.js` 記錄連續失敗次數與上次成功時間，2 次失敗顯示橫幅（頂部導覽下方、全寬、`立即重試`），恢復時隱藏、`role="status"` 宣告 `已重新連線` 並重新載入目前工具。驗證：測試 Service stops and recovers 與 One failure only（以 route 控制 `/api/status` 成功／失敗序列）。

## 4. 文件與驗收

- [x] 4.1 [after: 3.1] `docs/design/console.md` 移除 §6 的「載入中、讀取失敗與重試、服務無法連線」待辦並描述規則，`docs/design/frontend.md` 加入 `shell/page-state.js`；`node scripts/test-control-panel.cjs` 與 `cargo test` 通過；1440／390 截圖（含橫幅與失敗區塊，以 route mock 製造）存 repo 外、無文件層級水平溢位。
