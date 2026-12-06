## 0. 前置

- [x] 0.1 確認 `mini-app-gateway` 已完成（第二個伺服器、session／refresh、白名單 API、`/shared/*` 與 `/mini/*` 靜態路徑可用）；未完成不開工。

## 1. 共用邏輯

- [x] 1.1 [after: 0.1] 落實「Shared front-end logic」（design「共用邏輯」）：逐一把候選函式搬到 `views/js/shared/`，桌面改從這裡載入，更新 `docs/design/frontend.md` 載入順序；搬不乾淨的列在任務下方不搬。驗證：每搬一個跑 `scripts/test-views.cjs`，最後全綠（「Desktop behavior is unchanged after moving shared logic」）。
  - 沒搬的：記憶草稿驗證（標題 60、標籤 30、有效期格式）桌面版沒有前端驗證函式（由伺服器驗證，前端只在 `memoDraftOf` 以前 60 字預填標題），沒有東西可搬，手機版輸入框用 maxlength；`todoStoreReload` 留在桌面 `planning/todo-store.js`（它讀控制台的 `/api/todos`，手機版用自己帶通行證的請求）。已搬：`shared/` 的 timezone、date、icons、todo-store、draft-diff、advice-memo。

## 2. 手機版骨架

- [x] 2.1 [after: 1.1] 落實「Mini App start and session」與「Mini App navigation and refresh」（design「手機版架構」「啟動與通行證」「主題」）：index.html（無 inline script）、api.js、app.js、頁籤、hash 路由、BackButton、前景重抓、觸覺回饋、429 提示。驗證：手機版畫面測試（假 `Telegram.WebApp` 與假 API）涵蓋「Opened outside Telegram」「Token is refreshed before expiry」「Session limit reached」「Back button closes the detail」、通行證不出現在 URL 與 storage。

## 3. 三個頁籤（design「各頁」）

- [x] 3.1 [after: 2.1] 落實「Mini App calendar tab」。驗證：測試涵蓋「Selecting a day lists its items」、月週切換。
- [x] 3.2 [after: 2.1] 落實「Mini App todos tab」。驗證：測試涵蓋「Completing a todo」「Failed completion is reverted」、新增與編輯面板、取消需確認。
- [x] 3.3 [after: 2.1] 落實「Mini App inbox tab」與「Mini App discussion sheet」。驗證：測試涵蓋「Informational memo saved from the phone」「Kind label switches the bottom bar」「Polling stops when the sheet closes」、提議採用、圖片以 blob 顯示、相關展開。

## 3b. 閘道小修

- [x] 3.4 [after: 0.1] `mini-app-gateway` 的選單按鈕：只在 Mini App 實際「開→關」切換（執行期間由啟用變停用，或清空網址）時送 `setChatMenuButton` default；啟動時本來就是停用則不送，避免蓋掉擁有者在 BotFather 自訂的選單按鈕。啟用時照舊送 web_app。驗證：單元測試涵蓋停用狀態啟動不呼叫、啟用→停用呼叫一次 default、啟用狀態啟動呼叫 web_app。

## 4. 文件與整體驗證

- [x] 4.1 [after: 3.1, 3.2, 3.3, 3.4] `AGENTS.md` 補手機版前端段落；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter` 通過，桌面與手機版畫面測試全綠，契約測試全綠。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者在手機 Telegram 打開 Mini App，走過行事曆（點日期）、待辦（完成、新增）、收件匣（記下來、切換類型、討論一句），淺色深色各看一次。（擁有者已驗收 2026-12-06）
