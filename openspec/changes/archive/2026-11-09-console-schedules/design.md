## Context

排程頁（`#view-schedule`）目前是 `src/static/js/schedule/list.js` 畫的表格，「詳情」按鈕呼叫 `openScheduleDrawer`（`src/static/js/schedule/drawer.js`）開 modal 抽屜編輯。行事曆（`renderCalendar` 的日明細與格內排程）與總覽（本日排程列）也呼叫 `openScheduleDrawer`。

後端已具備全部所需接口，不需修改：

- `GET /api/schedules?status=all|active|paused|failed|done`：回傳 `ScheduleSummary`（`id, title, kind, cron, is_recurring, next_run, status, chat_id, message_thread_id, sphere, project_name, agent_type, agent_model, template_id, paused_at, last_run_at, last_result, last_error`）。`next_run`、`last_run_at`、`paused_at` 是 UTC 字串 `YYYY-MM-DD HH:MM:SS`。
- `GET /api/schedules/{id}`：另含 `prompt`、`project_id`。
- `PUT /api/schedules/{id}`：`{ title, prompt, sphere, chat_id, message_thread_id, agent?: { agent_type, agent_model, project_id } }`，不能改 `cron`。
- `POST /api/schedules/{id}/pause`、`/resume`；`DELETE /api/schedules/{id}`（404 表示不存在）。恢復過期一次性排程回錯誤 `這個一次性排程的時間已過，請先修改時間`。
- `cron`：recurring 時是 croner 解析的 cron 表示式（5 欄，`分 時 日 月 週`），以 `scheduler.timezone` 解讀；一次性時是本地時間字串（如 `2026-11-10 09:00`）。

既有可重用：`openConfirmDialog`（`src/static/js/settings/readfirst.js`，共用 `role="alertdialog"` 確認框，支援 `alternative`）、`populateModelSelect` 與 `fetchModels`（`src/static/js/settings/models.js`）、`.list-detail` 雙欄樣式（`src/static/css/pages.css`）、`writeView`／`resolveView`（`src/static/js/shell/url.js`）。

## Design Source

- Source：`docs/design/mockups/ComboSchedules.dc.html`（2026-11 定案畫板「排程」），規則見 `docs/design/console.md` §2、§3。
- Cache：`.spectra/design-cache/console-schedules/ComboSchedules.dc.html`、`.spectra/design-cache/console-schedules/console.md`

| 元素 | 值 |
| --- | --- |
| 清單欄 | `flex: 1 1 380px; max-width: 520px`，白底，右邊框 `#E4E4E7` |
| 清單標題 | `排程` 18px/600，右側 `N 個` 13px `#52525B` |
| 篩選 tab | `role="tablist"`、`role="tab"`＋`aria-selected`；12px，padding `4px 10px`，圓角 999px；選中 底 `#18181B` 字 `#FFFFFF` 邊 `#18181B`；未選 底 `#FFFFFF` 字 `#18181B` 邊 `#D4D4D8`；文字 `<label> <count>` |
| 清單列 | 全寬 `<button>`，padding `12px 20px 12px 17px`，左邊條 3px（選中 `#2449D8`，否則透明），下邊 `#F4F4F5`，選中底 `#EEF2FF`、`aria-current="true"`；grid `1fr auto`、gap `4px 12px`；第一行 標題 500＋狀態膠囊；第二行 `規則 · Agent` 12px `#52525B`＋下次執行 12px `#3F3F46` tabular-nums；hover `#F4F4F5` |
| 狀態膠囊 | 12px，padding `1px 8px`，圓角 4px；啟用中 `#DCFCE7`/`#166534`；已暫停 `#F4F4F5`/`#3F3F46`；上次失敗 `#FEE2E2`/`#991B1B`；已結束 `#F4F4F5`/`#52525B` |
| 空清單 | `沒有「<篩選名>」的排程。` padding 20px `#52525B` |
| 詳情欄 | `flex: 999 1 560px`，padding `24px 32px 72px`，gap 16px，內容 `max-width: 860px` |
| 詳情標題 | 小字 `排程 · <規則>` 12px `#52525B`；標題 `h2` 22px/600 |
| 暫停／恢復 | 13px，padding `7px 14px`，邊 `#D4D4D8`，白底，圓角 6px |
| 刪除… | 同尺寸，邊 `#FCA5A5`，字 `#B42318` |
| 狀態列 | 13px `#3F3F46`，gap 24px：`狀態 <b>`（色同膠囊字色）、`下次執行 <b>`、`上次執行 <b>` |
| 失敗區塊 | `role="alert"`，padding `12px 14px`，圓角 8px，底 `#FEF2F2` 字 `#991B1B`，行高 1.6 |
| 欄位卡 | 白底，邊 `#E4E4E7`，圓角 10px；每列 padding `14px 18px`，下邊 `#F4F4F5`，hover `#FAFAFA`；`修改` 按鈕 13px padding `4px 10px` 邊 `#E4E4E7`；未儲存標記 11px 底 `#FFEDD5` 字 `#7C2D12` |
| 長文（Prompt） | 收合時 `max-height: 5.1em`，超過 80 字提供 `展開全文`／`收合` |
| 按鈕組選中 | 底 `#18181B` 字 `#FFFFFF`；未選 白底邊 `#D4D4D8` |
| 儲存列 | padding `12px 16px`，圓角 8px，底 `#FFEDD5` 字 `#7C2D12`；`捨棄`（透明底、邊 `#D6B49A`）、`儲存`（底 `#18181B` 字白） |
| 刪除確認 | 標題 `刪除排程「<標題>」？`；內文 `刪除後不會再執行，也無法復原。只想暫時停掉的話，可以改用「暫停」。` |

色值以 `src/static/css/tokens.css` 既有 token 表達，沒有對應 token 的（`#FCA5A5`、`#D6B49A`）照抄。

## Goals / Non-Goals

**Goals:**

- 排程頁依畫板改為「清單 → 詳情」，能篩選、看懂規則與上次結果、就地修改、暫停／恢復、刪除。
- 行事曆與總覽的排程入口統一導向排程頁詳情，移除抽屜。

**Non-Goals:**

- 後端修改；網頁改時間／規則；`＋ 新增排程` 按鈕與一句話建立（`schedule-nl-create`）；手機版點進去／返回；立即執行按鈕。

## Decisions

### 清單一次取全部、前端篩選

載入時呼叫 `GET /api/schedules?status=all`，篩選與各 tab 數量在前端依同一套狀態推導計算。推導：`status === 'done'` → 已結束；否則 `paused_at` 有值 → 已暫停；否則 `last_result === 'failed'` → 上次失敗；否則 → 啟用中。與後端 `status` 篩選定義一致。替代方案是每切 tab 打一次 API，但畫板的 tab 要顯示數量，需要全部資料。

### 增加「已結束」tab

畫板只有全部／啟用中／已暫停／上次失敗；但大腦 `schedule_remove` 會把排程標成 `done`，這些排程仍存在。`全部` 包含已結束，另加 `已結束` tab 讓它們可被找到並刪除。

### 選定排程放進網址 section

`?view=schedule&section=<id>`。`resolveView` 對 schedule 接受正整數字串；`writeView` 寫入目前選定 id。載入時 section 指向的排程不在清單中（含已刪除）或未指定 → 選目前篩選結果第一項；清單為空 → 詳情顯示空狀態。從網址或行事曆進入時篩選重設為 `全部`，確保該排程可見。

### 行事曆與總覽改為導向排程頁

新增全域函式 `openScheduleDetail(id)`：設定 section 為 id、篩選為全部、切換到 Schedule 工具並選定。行事曆與總覽原本呼叫 `openScheduleDrawer` 的地方改呼叫它。抽屜（HTML、`drawer.js`、`#schedule-drawer*` 樣式）整個移除；`control-panel-usability` 的兩條抽屜需求隨之 REMOVED。替代方案是保留抽屜給行事曆用，但會維持兩套編輯介面。

### 詳情編輯採頁內草稿與儲存列

每個欄位先讀後改：按 `修改` 在原處展開輸入（文字、textarea、按鈕組或下拉），`確定` 保留為未儲存、`取消` 還原。所有未儲存欄位累計在儲存列；`儲存` 送一次完整 `PUT`，`捨棄` 還原全部。這與設定頁的「先讀後改＋儲存列」一致，但排程是立即生效，文案為 `N 項未儲存。儲存後下次執行就會套用，不需重啟。`。有未儲存變更時切換排程或篩選，用 `openConfirmDialog` 確認放棄。

### 聊天欄位以允許清單為按鈕組

聊天的選項來自 `GET /settings/api/config` 的 `chat.allowed`（label 優先，無 label 顯示 chat id），用按鈕組；排程目前的 `chat_id` 不在清單中時也列為一個選項。話題為文字輸入，空白表示主話題（送 `null`）。

### 模型下拉與 Agent 連動

模型下拉第一項 `跟隨 Agent 預設（<model>）`，值為空（送 `agent_model: null`），`<model>` 取 `config.agents[agent].model`，未設定時顯示 `跟隨 Agent 預設（profile 預設）`；其餘選項為 `fetchModels(profile)` 中 `enabled` 的模型。目前 `agent_model` 不在清單時仍列出以免遺失。換 Agent 時，若草稿模型不在新 profile 的已啟用清單，改回跟隨並在該列顯示 `模型已改回跟隨 Agent 預設`。

### 規則白話化在前端

新增 `src/static/js/schedule/rule.js`，提供 `scheduleRuleText(schedule)` 與 `scheduleTimeText(utcText, timezone)`。支援的 cron 形狀見規格範例；其他形狀原樣顯示 cron（等寬字）。時間以 `Intl.DateTimeFormat` 搭配 `scheduler.timezone` 格式化為 `YYYY-MM-DD HH:MM`；設定未載入時用瀏覽器時區。

## Implementation Contract

**Behavior**

- 進入排程頁：左欄顯示標題、`N 個`、五個篩選 tab（含數量）、排程列；右欄顯示選定排程詳情。
- 列與詳情的狀態、規則、下次執行、上次執行依規格；暫停中的下次執行顯示 `已暫停`，已結束顯示 `—`；`last_run_at` 為空顯示 `尚未執行`，否則 `<時間> · 成功|失敗|略過`。
- 欄位：標題（文字，必填）、類型（按鈕組 個人／工作 ↔ `personal`／`work`）、聊天（按鈕組）、話題（文字，空白＝主話題）、Prompt（多行，必填，長文收合）；`kind === 'agent'` 時另有 Agent（下拉）、模型（下拉）、專案（下拉，第一項 `（無）`）。
- 暫停／恢復：未暫停顯示 `暫停`，暫停中顯示 `恢復`，已結束不顯示。成功後重新載入清單並保持選定，`role="status"` 提示 `已暫停`／`已恢復`。
- 刪除：`刪除…` 開確認框；確認送 `DELETE`，成功後從清單移除並選下一項（無則前一項，再無則空狀態），提示 `已刪除`；未暫停且未結束的排程，確認框提供 `改為暫停`。
- 已結束的排程仍可修改欄位與刪除。

**Interface**

- 全域函式：`refreshSchedules()`（保留名稱，nav.js 已呼叫）、`openScheduleDetail(id)`、`scheduleRuleText(schedule)`、`scheduleTimeText(utcText, timezone)`。
- 移除：`openScheduleDrawer`、`closeScheduleDrawer`、`hideScheduleDrawer`、`saveScheduleDrawer` 及 `#schedule-drawer*`、`#schedule-status-filter`、`#schedule-table` 標記。
- 新檔 `src/static/js/schedule/rule.js`、`src/static/js/schedule/detail.js`，於 `index.html` 依 `rule.js → list.js → detail.js` 順序載入，取代 `drawer.js`；`docs/design/frontend.md` 同步。

**Failure modes**

- 清單載入 503 或失敗：沿用 `#schedule-notice` 顯示錯誤，雙欄隱藏。
- 詳情載入失敗：詳情欄顯示錯誤文字，清單仍可用。
- 儲存失敗：保留草稿與儲存列，在儲存列上方以紅底區塊顯示後端 `error`（無則 `儲存失敗`）；前端驗證（標題、Prompt、聊天不可空）失敗時開啟該欄位編輯並顯示錯誤，不送請求。
- 暫停／恢復失敗：詳情以紅底區塊顯示錯誤；錯誤為一次性排程過期時，後面加上 `可以在 Telegram 請大腦修改時間。`。
- 刪除回 404：視同已刪除，重新載入清單。

**Acceptance criteria**

- `node scripts/test-control-panel.cjs` 新增並通過：篩選 tab 數量與切換、白話規則範例表、詳情先讀後改與儲存列、儲存 PUT body、儲存失敗保留輸入、模型跟隨 Agent 與換 Agent 重設、暫停／恢復、過期恢復錯誤提示、刪除確認與改為暫停、網址 section 還原、行事曆與總覽點排程導向排程頁、模型下拉等寬字、390 寬無水平溢位。
- 原抽屜測試（鍵盤 focus trap、inert、抽屜儲存）移除或改寫為排程頁測試；其他既有測試期望不變。
- `cargo test` 通過（`/static/` 資產與 script 載入順序測試）。

**Scope boundaries**

- In：`src/static/` 排程頁、行事曆／總覽的排程點擊、網址 section、抽屜移除、對應測試與 `docs/design/frontend.md`、`docs/design/implementation-gap.md`。
- Out：`src/settings/`、`src/db/`、`src/scheduler.rs` 等任何 Rust 程式；新增排程；改時間。

## Risks / Trade-offs

- [cron 白話化只涵蓋常見形狀] → 其他形狀原樣顯示 cron，不猜測。
- [移除抽屜改變行事曆的操作路徑] → 點排程仍一步到詳情，且網址可分享、重新整理可還原。
- [一次取全部排程] → 個人工具的排程數量小（目前正式環境 13 筆，實測值），不分頁。
