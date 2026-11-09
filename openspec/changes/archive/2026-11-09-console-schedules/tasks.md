## 1. 規則與清單

- [x] 1.1 實作「Plain-language schedule rule」：新增 `src/static/js/schedule/rule.js`，提供 `scheduleRuleText(schedule)` 與 `scheduleTimeText(utcText, timezone)`（設計「規則白話化在前端」），在 `index.html` 於 `list.js` 之前載入。規格範例表每一列與 UTC → `scheduler.timezone` 的 `YYYY-MM-DD HH:MM` 轉換都要有 `scripts/test-control-panel.cjs` 斷言，未支援的 cron 以等寬字原樣顯示。
- [x] 1.2 [after: 1.1] 實作「Schedule list with status filters」：排程頁改為 `.list-detail` 雙欄，左欄依 design 的 Design Source 數值畫標題與 `N 個`、五個 `role="tab"` 篩選（含數量）、排程列（標題、狀態膠囊、`規則 · Agent`、下次執行、選中 `aria-current="true"`）；以 `GET /api/schedules?status=all` 一次載入、前端推導狀態篩選（設計「清單一次取全部、前端篩選」）；空篩選顯示 `沒有「<篩選名>」的排程。`；載入失敗沿用 `#schedule-notice`。保留 `refreshSchedules()` 名稱。驗證：測試涵蓋規格的 Filter counts、Paused failure counts as paused、Empty filter 三個情境。

## 2. 詳情

- [x] 2.1 [after: 1.2] 實作「Schedule detail summary」與「Read-first schedule fields」：新增 `src/static/js/schedule/detail.js`，右欄顯示 `排程 · <規則>`、標題、狀態／下次執行／上次執行列、失敗時 `role="alert"` 的 `last_error`；欄位先讀後改（標題、類型按鈕組、聊天按鈕組來自 `chat.allowed`（設計「聊天欄位以允許清單為按鈕組」）、話題、Prompt 長文收合、agent 排程的 Agent／專案），未儲存標記與儲存列文案 `N 項未儲存。儲存後下次執行就會套用，不需重啟。`（設計「詳情編輯採頁內草稿與儲存列」），儲存送完整 `PUT /api/schedules/{id}`，前端必填驗證，失敗保留草稿並顯示錯誤，有未儲存時切換排程或篩選以 `openConfirmDialog` 確認。驗證：測試涵蓋 Failed run shows the error、Never run、Edit and save the title（斷言 PUT body）、Save failure keeps edits、Blank prompt、Switching with unsaved edits。
- [x] 2.2 [after: 2.1] 實作「Schedule model follows the agent」：agent 排程的模型下拉第一項 `跟隨 Agent 預設（<model>|profile 預設）` 送 `agent_model: null`，其餘為該 profile 已啟用模型，目前未啟用的模型仍列出；換 Agent 時不相容模型改回跟隨並顯示 `模型已改回跟隨 Agent 預設`。驗證：測試涵蓋 Follow the agent 與 Incompatible model resets，並斷言儲存送出的 `agent_model`。
- [x] 2.3 [after: 2.2] 實作「Pause, resume and delete from the schedule detail」：`暫停`／`恢復`（已結束不顯示）送對應 POST、保持選定並以 `role="status"` 提示；失敗顯示紅底錯誤，過期一次性排程附加 `可以在 Telegram 請大腦修改時間。`；`刪除…` 以 `openConfirmDialog` 開確認框（標題、內文照規格，未暫停未結束時提供 `改為暫停`），確認送 `DELETE`，選下一項／前一項／空狀態，404 視同已刪除。驗證：測試涵蓋 Pause a schedule、Expired one-time resume、Pause instead of delete（斷言沒有 DELETE 請求）、Delete a schedule。

## 3. 入口遷移與抽屜移除

- [x] 3.1 [after: 2.3] 實作「Selected schedule in the URL」與修改後的「Month calendar」：`resolveView`／`writeView` 支援 schedule 的 `section=<id>`（設計「選定排程放進網址 section」）；新增 `openScheduleDetail(id)`；行事曆日明細的排程列與總覽本日排程改呼叫它（月曆格內的排程色條仍屬日期按鈕的一部分，點擊選日期），切到排程頁、篩選為全部並選定（設計「行事曆與總覽改為導向排程頁」）。驗證：測試涵蓋 Reload keeps the selection、Open from the overview，並把原「calendar ... schedule opens drawer」測試改為斷言排程頁選定該排程；未知 id 選第一項。
- [x] 3.2 [after: 3.1] 移除排程抽屜（對應 `control-panel-usability` 被移除的「Keyboard accessible schedule drawer」與「Shell stays inert behind the schedule drawer」）：刪除 `src/static/js/schedule/drawer.js`、`#schedule-drawer*`、`#schedule-status-filter`、`#schedule-table` 標記與 `pages.css` 的抽屜樣式，`grep -rn "openScheduleDrawer\|schedule-drawer" src/static scripts` 無結果；抽屜的 focus trap／儲存測試改寫為排程詳情測試；依修改後的「Model selects use the monospace font」把等寬字測試改為檢查 agent 排程詳情的模型下拉。驗證：`node scripts/test-control-panel.cjs` 全數通過，除上述抽屜相關測試外不改其他測試期望。

## 4. 文件與驗收

- [x] 4.1 [after: 3.2] 同步文件並做整體驗收：`docs/design/frontend.md` 更新排程檔案（`rule.js`、`list.js`、`detail.js`，移除 `drawer.js` 與抽屜樣式描述）與載入順序，`docs/design/implementation-gap.md` 排程節標註網頁頁面已完成、網頁改時間與新增仍待後續；`cargo test` 與 `node scripts/test-control-panel.cjs` 通過；以 1440、1024、390 寬截圖檢查排程頁（截圖存在 repo 外），390 寬無文件層級水平溢位。
