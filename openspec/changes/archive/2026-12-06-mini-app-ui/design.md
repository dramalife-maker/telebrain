## Context

- 桌面前端是不打包的原生 JS，全域函式，依 `docs/design/frontend.md` 的載入順序以 `<script>` 引入，內嵌進執行檔。
- 可共用的候選函式：
  - `views/js/core/state.js`：`TAIWAN_TIMEZONE`
  - `views/js/planning/todo-store.js`：待辦資料暫存
  - `views/js/shell/icons.js`：`iconSvg`，以及 `decorateButton` 的純邏輯部分
  - `views/js/inbox/detail.js`：`diffDraftProposal`
  - 月曆週數計算：見 calendar-month-weeks 封存時的實作
  - 記憶草稿驗證：標題 60、標籤 30、有效期格式
- `mini-app-gateway` 提供以下介面：
  - `/mini/api/session`、`/mini/api/session/refresh`
  - 與控制台同形的白名單 API
  - 靜態路徑：`/`（`views/mini/index.html`）、`/mini/*`、`/shared/*`
  - CSP：`script-src 'self' https://telegram.org`，不允許 inline script。
- 原型：`dist/proto/miniapp.html`。

## Decisions

### 共用邏輯

- 搬到 `views/js/shared/` 的必須是**不碰 DOM 全域狀態**的函式。可以產生元素（例如 `iconSvg` 回傳 SVG），但不能讀 `currentInboxData`、`selectedInboxSection` 這類桌面狀態。
- 桌面版改從 `shared/` 載入，函式名稱不變；`frontend.md` 的載入順序把 `shared/` 放在最前面。
- 每搬一個都跑 `scripts/test-views.cjs`，確認桌面行為不變。
- 搬不乾淨的（和桌面狀態綁在一起的）不硬搬，手機版自己寫。

### 手機版架構

- `views/mini/index.html` 依序載入：`https://telegram.org/js/telegram-web-app.js`、`/shared/*.js`、`/mini/*.js`。不用 inline script 或 inline style 屬性，以符合 CSP。
- 檔案分工：
  - `mini/api.js`：通行證、續期、fetch 包裝（加 Bearer、401 處理、圖片轉 blob）。
  - `mini/app.js`：頁籤與路由。
  - `mini/calendar.js`、`mini/todos.js`、`mini/inbox.js`、`mini/thread.js`、`mini/sheet.js`：各頁畫面與下方面板。
- 狀態只放在記憶體，通行證不寫進任何儲存。
- 頁籤狀態以 URL hash 保存（`#cal`、`#todo`、`#inbox/212`），重新整理時回到同一頁；hash 裡不放通行證。

### 啟動與通行證

1. `Telegram.WebApp.ready()` 與 `expand()`；沒有 `initData`（不是從 Telegram 打開）時顯示「請從 Telegram 打開」，不呼叫 API。
2. `POST /mini/api/session`，失敗時顯示「驗證失敗，請關閉後重新打開」。
3. 通行證剩不到 10 分鐘時呼叫 refresh；refresh 回 401（超過 8 小時）時顯示重新打開的提示。

### 主題

- 用 Telegram 的 CSS 變數（`--tg-theme-bg-color`、`--tg-theme-text-color`、`--tg-theme-hint-color`、`--tg-theme-link-color`、`--tg-theme-button-color`、`--tg-theme-button-text-color`、`--tg-theme-secondary-bg-color`），沒有時用原型的淺色預設。
- 監聽 `themeChanged` 事件。
- 知會（紫）、到期（橘）沿用原型的語意色，深淺兩套。

### 各頁

- **行事曆**：
  - `GET /mini/api/calendar?from&to`：月檢視取當月顯示範圍，週檢視取當週。
  - 有項目的日期顯示小點；點日期列出當天待辦與排程（時間、標題）。點待辦打開待辦編輯面板，排程只顯示不能改。
- **待辦**：
  - `GET /mini/api/todos` 依到期分組：今天、本週、之後、無期限；已完成摺疊，點開才讀 `/todos/completed`。
  - 點圓圈 `PATCH` 完成，失敗時還原並顯示錯誤。
  - 編輯面板：標題、到期（日期與時間輸入）、類型（`/todo-types`）、備註；另有取消待辦（紅色，先確認）。
  - 右下 ＋ 開新增面板。
- **收件匣**：
  - `GET /mini/api/inbox` 分成待處理、已轉待辦，列上標知會／待辦；過期的收在最後。
  - 詳情頁：卡片內容（摘要、事實、下一步、待釐清問題、回覆草稿，回覆草稿可複製）、圖片（`/advice/:id` 與 images）、記憶草稿卡、相關、知會／待辦切換（`/kind`）。
  - 底部按鈕列：
    - 討論
    - 依類型顯示的主按鈕與次按鈕（知會：記下來為主；待辦：加入待辦為主）
    - 略過（紅色）
  - 記下來與桌面同一規則：知會卡記下後離開清單，提示有「復原」（呼叫 restore）。
  - 記憶草稿編輯面板：標題、標籤（建議來自 `/memories/tags`）、內容、有效期（+1 週、+1 月、永久）；相似記憶的新增／取代單選。
  - 相關：點記憶就地展開，內容取自 `/memories`；點清單內的卡片切換過去，已處理的就地展開摘要。
  - 有待處理提議時顯示提議框（欄位與桌面相同），可以採用或保留。
- **討論面板**：
  - 打開時 `GET /thread`，每 3 秒輪詢，關閉時停止。
  - 送出用 `POST /messages`。
  - 輸入 `/` 顯示指令選單，目前只有 `/reset`。
  - 助手回覆中顯示「思考中…」。
- **共同**：
  - 頁面 `visibilitychange` 回到前景時重抓目前頁籤。
  - 子頁與面板開啟時顯示 Telegram BackButton，按下返回。
  - 完成、記下來等成功操作觸發 `HapticFeedback.notificationOccurred('success')`。
  - 錯誤顯示在畫面底部的提示列；429 顯示「操作太頻繁，稍後再試」。

## Implementation Contract

**行為**：見 `mini-app-ui` spec。

**介面／資料**：只呼叫 `mini-app-gateway` 的白名單 API；新增 `views/js/shared/`、`views/mini/`。

**失敗模式**：
- 401 時嘗試續期，失敗就顯示重新打開的提示。
- 其他錯誤顯示提示列，不清掉畫面上的資料。

**驗收**：
- 桌面 `scripts/test-views.cjs` 全綠（共用邏輯搬家不改行為）。
- 新增手機版畫面測試（同一套工具，以假 `Telegram.WebApp` 與假 API）涵蓋 spec 情境。
- 實機：擁有者在手機 Telegram 走一遍三個頁籤。

**範圍**：
- 在內：上述。
- 不在內：後端、即時推播。

## Risks / Trade-offs

- [搬共用邏輯弄壞桌面] → 一次搬一個，每次跑桌面測試；搬不乾淨的不搬。
- [Telegram 各客戶端（iOS／Android／桌面）webview 差異] → 只用標準 DOM 與 Telegram 官方 API；擁有者實機驗收。
- [輪詢耗電] → 只在討論面板打開時輪詢，背景時停止。
