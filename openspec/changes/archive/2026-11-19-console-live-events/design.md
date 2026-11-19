## Context

- 控制台與 API 由 axum 0.8 提供（`src/settings/handlers.rs`），路由外層有 `same_origin_guard`（同源與 Host 檢查，含 DNS rebinding 防護）。
- 主資料庫連線池在 `Store::open`（`src/db/store.rs`）以 `SqlitePoolOptions` 建立，最多 5 條連線。寫入來源包括控制台 API、MCP 工具（大腦）、收件匣 runtime、建議 runner、同步引擎、排程器。
- sqlx 0.9 的 SQLite 連線提供 `lock_handle()` 與 `set_update_hook`，回呼帶有被修改的資料表名稱。
- 前端輪詢：`src/static/js/app.js` 以 `setInterval(refreshShell, POLL_MS)` 每 3 秒更新頁首（`refreshStatus`、`refreshBrain`、`refreshInboxBadge`、`refreshAdviceThread`）；`src/static/js/settings/chat.js` 的日誌每 3 秒更新。其他畫面只在開啟時載入。
- 前端檔案結構與載入順序規則見 `docs/design/frontend.md`。

## Goals / Non-Goals

**Goals：** 資料一變，控制台各畫面在 1 秒內反映；不漏掉任何寫入來源；沒有變化時不發請求；斷線時仍可用。

**Non-Goals：** 見 proposal。

## Decisions

### 傳輸：SSE

使用 Server-Sent Events（`axum::response::sse`），單向推送即可，瀏覽器 `EventSource` 內建重連，走一般 HTTP 所以沿用 `same_origin_guard`。替代方案 WebSocket 需要雙向協定與自行重連，這裡用不到。

### 事件格式

每個事件為 `event: <topic>`、`data: {}`。連線建立時先送 `event: hello`。每 25 秒送一則註解行（`: ping`）維持連線。主題清單：

| 主題 | 觸發來源 |
|---|---|
| `todos` | 資料表 `todos`、`todo_types` |
| `todo-sync` | `todo_connectors`、`todo_sync_settings`、`todo_sync_links`、`todo_sync_runs` |
| `schedules` | `schedules`、`followups` |
| `inbox` | `inbox_candidates`、`inbox_advice_batches`、`inbox_advice_inputs` |
| `advice-thread` | `inbox_advice_messages`、`inbox_advice_batches` |
| `memory` | `memories` |
| `projects` | `projects`、`project_proposals` |
| `sessions` | `sessions` |
| `settings` | `app_settings`、`agents`、`agent_models`、`chat_allowed`、`inbox_whitelist` |
| `status` | 執行狀態快照有變化 |
| `brain` | `GET /api/brain` 的內容有變化 |
| `logs` | 最新日誌檔大小或修改時間有變化 |

`doc_downloads`、`audit_log` 及未列出的資料表不產生事件。

### 事件中心與合併

新增 `src/settings/events.rs`：持有 `tokio::sync::broadcast` 發送端與每個主題的「待送」旗標。

- update hook 回呼只把對應主題的旗標設為待送並喚醒一個背景任務，不做 I/O、不取鎖等待。
- 背景任務在被喚醒後等待 200 毫秒，把所有待送主題各送出一次並清除旗標，因此同一主題 200 毫秒內的多次寫入合併成一次。
- hook 在 `SqlitePoolOptions::after_connect` 中為每條連線安裝；事件中心在 `Store::open` 前建立並傳入。測試與 CLI 用的其他連線池不安裝 hook。
- 交易回滾的寫入也可能觸發事件；前端只會多重抓一次，可接受。

### 非資料庫狀態的偵測

背景任務每 1 秒計算：執行狀態快照（與 `GET /api/status` 同來源）的雜湊、`GET /api/brain` 回應內容的雜湊、最新日誌檔的大小與修改時間；與上次不同才送出對應主題。沒有訂閱者時跳過計算。

### 端點與連線限制

`GET /api/events` 回傳 `text/event-stream`，套用 `same_origin_guard`。同時最多 16 條連線，超過回 HTTP 503。訂閱者落後導致 broadcast 回報 lagged 時，送出一則 `event: resync`，前端收到後重抓全部。

### 前端分派

新增 `src/static/js/core/events.js`：
- `onLiveEvent(topic, handler)` 註冊處理函式；`resync` 與重連成功時呼叫所有已註冊的處理函式。
- 建立單一 `EventSource('/api/events')`。`onerror` 時把連線狀態設為斷線，啟動每 30 秒一次的保底輪詢（呼叫所有處理函式）；`onopen`（重連成功）時停止保底輪詢並呼叫所有處理函式一次。
- 移除 `app.js` 的 3 秒 `setInterval` 與日誌的 3 秒輪詢，改為註冊事件：
  - `status`、`brain` → 頁首狀態與大腦；`inbox` → 收件匣數字與收件匣清單；`advice-thread` → 目前開著的建議討論；`logs` → 日誌（僅在日誌畫面可見時重抓）。
  - `todos` → 目前顯示中的待辦、行事曆、總覽；`schedules` → 排程清單與詳情，以及行事曆與總覽（排程會顯示在上面）。
  - `memory`、`projects`、`sessions` → 情境畫面與總覽的 agent 區塊；`todo-sync`、`settings` → 設定頁對應區塊。
- 只重抓目前可見的畫面；隱藏中的畫面在切換回來時照現有邏輯載入。
- 正在編輯中的表單（例如待辦對話框、連接器抽屜、設定表單有未儲存變更）不被重抓覆蓋：重抓只更新清單與唯讀區塊。
- 頁首狀態燈：推送連線斷線時顯示 `連線中斷，重新連線中…`；重連後恢復原本顯示。

## Implementation Contract

**In scope：** 事件中心、update hook、非 DB 狀態偵測、`/api/events`、前端分派與保底輪詢、移除 3 秒輪詢、頁首斷線顯示、`docs/design/frontend.md` 補上 events.js 的位置與載入順序。

**驗收：**
- `cargo test --lib`：寫入 `todos` 後訂閱者收到一次 `todos`；200 毫秒內寫 5 次只收到一次；寫入 `audit_log` 不產生事件；執行狀態改變時收到 `status`；`/api/events` 回 `text/event-stream` 並先收到 `hello`；不合格的 Host 被 `same_origin_guard` 擋下；第 17 條連線回 503；lagged 時送 `resync`。
- `node scripts/test-control-panel.cjs`（連跑兩次 exit 0）：以模擬的事件串流驗證收到 `todos` 後待辦畫面重抓、收到 `inbox` 後收件匣數字更新；事件串流失敗時進入 30 秒保底輪詢並顯示 `連線中斷，重新連線中…`、恢復後重抓並停止輪詢；頁面載入後沒有 3 秒週期請求；編輯中的待辦對話框不被重抓覆蓋。
- 手動：telebrain 重啟後，在 Telegram 請大腦新增待辦，控制台總覽 1 秒內出現該待辦（由 pm2 上線時確認）。

**Out of scope：** WebSocket、事件帶資料、Telegram 行為、資料庫結構。

## Risks / Trade-offs

- [update hook 回呼在 SQLite 執行緒內執行] → 只設旗標與喚醒，不阻塞。
- [寫入頻繁時前端重抓過多] → 每主題 200 毫秒合併；前端只重抓可見畫面。
- [長連線佔用瀏覽器同主機連線數] → 每個分頁只開一條 SSE。
- [舊瀏覽器或代理切斷長連線] → `EventSource` 自動重連，期間有 30 秒保底輪詢。

## Migration Plan

無資料變更。重啟 telebrain 後生效。回滾：還原程式即回到 3 秒輪詢。

## Open Questions

無。
