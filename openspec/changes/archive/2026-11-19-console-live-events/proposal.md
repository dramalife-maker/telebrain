## Why

控制台目前全靠 HTTP 輪詢：頁首每 3 秒（`POLL_MS`）抓執行狀態、大腦、收件匣數字與建議討論，設定頁日誌開著時也每 3 秒抓一次；待辦、行事曆、總覽、收件匣清單、排程等畫面只在開頁時載入。結果是大腦在 Telegram 改了待辦、背景工作產生建議時，控制台要等輪詢或重新整理才看得到，沒有變化時也一直發請求。使用者要求改成後端有變化就主動推給前端。

## What Changes

- 新增 `GET /api/events`（Server-Sent Events），推送「哪一類資料變了」的事件，事件不帶資料內容；前端收到後用既有 API 重抓。
- 後端在主資料庫連線池的每條連線掛 SQLite update hook，依被修改的資料表對應事件主題，因此控制台 API、大腦 MCP、收件匣背景工作、同步引擎的寫入都會觸發通知；同一主題在短時間內多次變動合併成一次。
- 不在資料庫裡的狀態（執行狀態、大腦狀態、日誌）由後端每秒比對一次，有變化才推送。
- 前端改用單一 `EventSource` 連線分派事件：頁首、日誌、待辦／行事曆／總覽、收件匣清單與建議討論、排程、情境（記憶、專案、session）、外部同步設定都依事件重抓。
- 移除現有的 3 秒輪詢；推送連線斷掉時自動重連，斷線期間改為每 30 秒輪詢保底，重連後重抓一次全部並停止輪詢；頁首顯示斷線狀態。

## Non-Goals

- WebSocket 或雙向通訊；前端的操作仍走既有 HTTP API。
- 事件夾帶資料內容或差異。
- 多使用者或跨裝置的權限分流（沿用既有同源檢查）。
- Telegram 端行為。

## Capabilities

### New Capabilities

- `console-live-events`：伺服器推送事件端點、資料表與狀態變動的事件來源、前端事件分派與斷線保底。

### Modified Capabilities

（無）

## Impact

- Affected specs: console-live-events（新）
- Affected code:
  - Modified: src/db/store.rs, src/settings/handlers.rs, src/settings/mod.rs, src/settings/state.rs, src/settings/tests.rs, src/main.rs, src/static/js/app.js, src/static/js/core/state.js, src/static/js/shell/status.js, src/static/js/settings/chat.js, src/static/js/planning/*.js, src/static/js/inbox/*.js, src/static/js/schedule/*.js, src/static/js/data/*.js, src/static/js/settings/todo-sync.js, src/static/index.html, scripts/test-control-panel.cjs, docs/design/frontend.md
  - New: src/settings/events.rs, src/static/js/core/events.js
  - Removed: none
- 需要重啟 telebrain；無資料庫結構變更。
