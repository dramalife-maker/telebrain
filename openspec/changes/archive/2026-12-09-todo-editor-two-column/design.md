## Context

- 彈窗 DOM：views/index.html:1151-1200；參數區 `#todo-editor-params`（目前依連接器 label 產生欄位，沒有連接器時隱藏）。
- 參數渲染與收集：views/js/planning/todos.js:591、:736、:847；views/js/schedule/automation.js:25 也用到 `#todo-editor-params`。
- 既有測試：scripts/test-views.cjs:10680、13756-13766、14646-14657。
- 來源行：既有 `#todo-editor-source`；advice-multi-todo（進行中）會讓一張卡有多筆待辦。

## Decisions

- 版面：`#todo-editor-dialog` 內加兩欄容器（CSS grid 1fr 1fr，gap 22px），`@media (max-width: 760px)` 改單欄；`.actions` 在兩欄下方。
- 參數表格 DOM：`<table class="todo-params">`，每列 `data-param` 為 key；連接器列的 key 是 `<code>` 文字＋`title`（label／description）；其他列 key 是 `<input class="todo-param-key">`，刪除鈕 `btn-icon tone-danger`＋`#i-trash`、aria-label「刪除參數 <key>」；新增鈕 `btn-icon-text`＋`#i-plus`＋「新增參數」。
- 值：有選項用 select（保留不在選項中的舊值），其他用 input；`data-param` 維持在值的 input／select 上，讓既有測試選擇器仍可用。
- 收集：比較開啟時的 params 與目前表格，送出變更的 key；刪除列或清空值送空字串；key 改名＝舊 key 送空字串＋新 key 送值。
- 驗證：key 去空白後不得為空、不得重複（含與連接器 key 重複）；錯誤顯示在表格下方，並阻擋儲存。
- `看 JSON`：切換鈕用 `btn-icon-text small`＋既有圖示（例如程式碼或眼睛圖示）＋「JSON」（圖示優先）；內容是唯讀 `<pre>`，內容為存檔後的 params（排序依表格順序）。
- 換類型：重新取連接器參數；舊列中新連接器有定義的 key 轉為連接器列（保留值），其餘轉為一般列。
- 來源：右欄底部；收件匣建議時顯示「收件匣建議 #<id> <標題>」可點；若該卡另有待辦，附「（這張建議另有待辦 #12）」（advice-multi-todo 已上線，必須實作：資料可由前端讀該建議的 API 取得標題與 `todo_ids`，或由待辦 API 帶出）。
- 圖示優先：關閉 ✕、取消（`btn-icon-text tone-danger`＋`#i-x`）、儲存（`btn-icon-text`＋`#i-save`）維持。

### 手機版

- views/mini/todos.js `miniTodoSheet`：類型欄位下方加參數表格；每列 key 在上、value 在下；刪除鈕 44px 觸控尺寸；新增鈕全寬。
- 參數表格的資料與收集邏輯盡量與控制台共用（例如抽成 views/js/shared 的函式，Mini App 載入同一支）。
- 連接器參數定義：沿用控制台用的唯讀端點，加入 Mini App 閘道允許清單；回應不得含 token、URL。

## Implementation Contract

- **行為**：見 spec delta。
- **驗收**：`scripts/test-views.cjs` 涵蓋雙欄與窄螢幕單欄、連接器列顯示 key 與 tooltip、選項下拉、其他 key 可改名／刪除、新增列、看 JSON、清空即刪、重複 key 擋存檔、換類型保留、沒有連接器仍顯示；既有參數測試改成 key 文字。