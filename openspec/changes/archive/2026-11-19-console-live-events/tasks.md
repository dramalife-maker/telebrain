## 1. 後端事件

- [x] 1.1 落實 Requirement「Change detection for every writer」的資料庫部分與 design「事件中心與合併」：新增 `src/settings/events.rs`（broadcast、每主題待送旗標、200 毫秒合併的背景任務、資料表→主題對應）；`src/db/store.rs` 的 `Store::open` 以 `after_connect` 為主連線池每條連線安裝 update hook（回呼只設旗標、喚醒）；事件中心於啟動時建立並注入（`src/main.rs`、`src/settings/state.rs`）。驗證：events.rs 與 store 測試涵蓋寫 `todos` 收到一次 `todos`、200 毫秒內 5 次只收一次、`audit_log` 不產生事件、對應表全數覆蓋（修改前失敗）。
- [x] 1.2 [after: 1.1] 落實同一 Requirement 的非資料庫部分與 design「非資料庫狀態的偵測」：每秒（僅在有訂閱者時）比對執行狀態快照、`/api/brain` 內容、最新日誌檔大小與修改時間，變化時送 `status`／`brain`／`logs`。驗證：測試以替換的狀態來源斷言變化時送出、未變化時不送、無訂閱者時不計算。
- [x] 1.3 [after: 1.1] 落實 Requirement「Server-sent change events」與 design「傳輸：SSE」「事件格式」「端點與連線限制」：`GET /api/events`（`text/event-stream`、先送 `hello`、25 秒註解行、上限 16 條、lagged 送 `resync`），套用 `same_origin_guard`。驗證：`src/settings/tests.rs` 新增內容類型與 `hello`、Host 檢查拒絕、第 17 條回 503、lagged 送 `resync` 的測試（修改前失敗）。

## 2. 前端

- [x] 2.1 [after: 1.3] 落實 Requirement「Console refreshes on events with a polling fallback」的核心與 design「前端分派」：先讀 `docs/design/frontend.md`；新增 `src/static/js/core/events.js`（`onLiveEvent`、單一 `EventSource`、`resync`／重連時全部重抓、斷線 30 秒保底輪詢、頁首 `連線中斷，重新連線中…`），在 `index.html` 依載入順序加入；移除 `app.js` 與 `settings/chat.js` 的 3 秒輪詢，頁首與日誌改為註冊事件；更新 `docs/design/frontend.md`。驗證：`scripts/test-control-panel.cjs` 以模擬事件串流新增「無 3 秒週期請求」「收到 inbox 更新數字」「串流失敗顯示斷線並 30 秒輪詢、恢復後重抓並停止」案例（修改前失敗）；既有測試若依賴 3 秒輪詢，改為送出對應事件觸發，不改斷言內容。
- [x] 2.2 [after: 2.1] 落實同一 Requirement 的各畫面註冊：待辦／行事曆／總覽、收件匣清單與建議討論、排程清單與詳情、情境（記憶、專案、session）與總覽 agent 區塊、設定頁外部同步與設定區塊；只重抓可見畫面；有未儲存變更的表單（待辦對話框、連接器抽屜、設定表單）不被覆蓋。驗證：控制台測試新增「收到 todos 後總覽出現新待辦」「收到 schedules 後排程清單更新」「待辦對話框有未儲存內容時收到 todos 不覆蓋」案例（修改前失敗）。

## 3. 整體驗證

- [x] 3.1 [after: 1.2, 2.2] 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`、`node scripts/test-control-panel.cjs`（連跑兩次 exit 0），回報實際數字。
