## 1. 後端

- [x] 1.1 落實 Requirement「Parameter options can be fetched before saving」：`POST /api/todo-connectors/options-preview`，金鑰規則共用 `/tools` 的實作，選項整理共用快取抓取的實作（不複製規則），不寫資料庫。驗證：單元測試涵蓋成功、外部失敗（200＋`options_error`、遮罩金鑰）、不合法 url／options_source 400、未知 id 404、呼叫後連接器與快取不變；契約測試加「存檔前抓選項」。
- [x] 1.2 落實 Requirement「Test push saves the dialog and uses parameter values」的後端部分：test-push 接受選填 `params`，依「params → 預設值 → 空白」解析，必填仍空時 400 列出顯示名稱且不呼叫外部；未定義名稱忽略；無本文維持相容。驗證：單元測試涵蓋三種來源、必填缺少不呼叫外部、未定義名稱；預期轉綠的新契約測試：預設值帶入、缺必填 400。

## 2. 前端

- [x] 2.1 [after: 1.1, 1.2] `views/js/settings/todo-sync.js`：AI 建議後自動抓選項、未存參數的「抓取選項」、已存且來源未變沿用 refresh-options；試推／預覽前一律存目前內容（既有連接器不改啟用狀態），存後重畫參數列；試推確認框列出參數（預填預設值、有選項用下拉）並送 `params`。驗證：test-views 涵蓋規格情境「Options appear before the first save」「Value chosen in the confirmation」「Edited connector is saved before the push」，及存後「重新抓取」立即出現；既有連接器情境不放寬斷言。

- [x] 2.2 落實 Requirement「Dialog close controls are icons」：`#todo-sync-close` 與 `#changelog-close` 改成同一種 X 圖示樣式（inline SVG 或 CSS，不加圖示套件；共用一個 class），保留 `aria-label="關閉"`、至少 32×32、可見 focus ring，行為不變。驗證：test-views 斷言兩個按鈕無可見文字、accessible name 為「關閉」，既有用這兩個選擇器的情境照常通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2] `make build`、`make test`、`make linter`、`make wire` 通過；`scripts/test-views.cjs` 通過；`make contract-test` 全綠；`spectra validate connector-test-push-flow`。
