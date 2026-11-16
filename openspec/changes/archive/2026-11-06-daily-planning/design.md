## Context

本變更是控制台改版第 2 批，建立在 `control-console-shell` 的外殼上：總覽工具、`view`／`section` 網址、頂部列頁面動作區。該變更必須先完成。

現有資料：

- `todos`：`due_at` 為文字，MCP 工具說明的格式是 `YYYY-MM-DD` 或 `YYYY-MM-DD HH:MM`，但寫入時未驗證，舊資料可能是其他字串。
- `schedules`：`next_run` 為 UTC；`src/schedules.rs` 的 `next_after` 依 `cron`、時區計算下一次觸發。
- `followups`：agent 定時回來檢查的工作，狀態為 `active`、`done`、`abandoned`。
- `UserDataStore` 已有 `add_todo`、`list_todos`、`set_todo_status`、`todo_exists`、`list_followups`。

Telegram 與 MCP 的待辦操作維持不變，網頁是第二入口，兩邊共用同一張表。

## Goals / Non-Goals

**Goals:**

- 總覽打開就知道今天要做什麼，並能完成、取消、新增待辦。
- 月曆同時呈現待辦與排程，未來排程不必自行解讀 cron。
- 所有日期判斷依 `scheduler.timezone`。

**Non-Goals:**

- 外部待辦同步、Notion 分流。
- 收件匣候選與建議：第 3 批。
- 網頁新增排程、編輯待辦內容或日期、拖曳改期、排程歷史。
- 操作 followups、網頁聊天。

## Decisions

### 日期分組由伺服器計算

`GET /api/todos` 回傳 `today` 與每筆解析後的 `due_date`、`due_time`，前端只做呈現。替代方案是在瀏覽器計算，但瀏覽器時區可能和 `scheduler.timezone` 不同。

### 無法解析的 due_at 視為未排日期

只接受 `YYYY-MM-DD` 與 `YYYY-MM-DD HH:MM`。其他舊值的 `due_date` 為 null，列在未排日期，並保留原字串 `due_at` 顯示。網頁新增時嚴格驗證，不合法回 HTTP 400。不做資料遷移，避免修改 Telegram 建立的內容。

### 重複排程每日只算第一次

`GET /api/calendar` 對每個排程，從 `max(from 當日開始, 現在)` 呼叫 `next_after`，記錄該日後跳到隔日開始再呼叫，直到超過 `to`。每筆排程每天最多一次計算與一個項目，範圍上限 42 天，因此單一排程最多 42 次計算；每分鐘觸發的 cron 也不會產生大量項目。項目含該日第一次的本地時間。替代方案是列出全部觸發時間，資料量沒有上限，因此不採用。

### 無法計算的排程不中斷月曆

`next_after` 回錯時略過該排程並寫 warning log，回應的 `skipped_schedules` 計入數量，行事曆顯示「有 N 個排程無法顯示」。

### 月曆只顯示未完成待辦

`GET /api/calendar` 只回 `open` 待辦。替代方案是同時顯示已完成項目，但會讓月曆變雜，且 `todos` 沒有完成時間欄位。

### 復原留在列內

完成或取消後，該列留在清單並顯示「復原」，直到下次重新載入清單。復原呼叫 `PATCH` 改回 `open`。替代方案是確認框，但完成待辦是低風險高頻動作。

### 資料在進入頁面與操作後更新

總覽與行事曆在進入工具、切換月份、完成操作後讀取，不做週期輪詢。Telegram 端的變更要到下次進入或重新整理才出現。

### 新增待辦共用一個表單

頂部列的「新增待辦」展開當前頁面右側的新增表單並移入焦點。表單預設隱藏，可關閉並保留草稿，含內容與可選日期，預設日期為目前選定日；今日清單檢視預設今天。成功後保留表單以便連續新增，失敗保留輸入與錯誤。

### 月曆與今日清單左右並排

總覽與行事曆沿用暖灰底、酒紅重點與細線分隔。桌面左側月曆約占三分之二、右側今日／選定日清單約占三分之一，右欄至少保留可閱讀寬度。月曆六週依剩餘視窗高度分配，日期格至少 44px；清單過長僅右欄捲動。總覽運行狀態與連結縮成橫向摘要，Agent 進行中列在右側今日清單之後。行事曆未排日期預設收合並顯示筆數。窄於 960px 時回到月曆在上、明細在下的自然捲動版面，避免兩欄過窄。替代方案是只調整行事曆，但總覽仍有相同的捲動問題；全尺寸月曆固定高度則無法配合桌面視窗。

### 月曆週起始為週日

月曆固定六列七欄，週日在最左，範圍最多 42 天。

## Implementation Contract

**Behavior**

- 總覽桌面顯示緊湊運行摘要、左側大月曆及右側今日清單（逾期、今天、未排日期）與 agent 進行中；窄視窗改為月曆在前的上下排列。
- 點迷你月曆某天，清單標題改為該日，列出該日待辦與排程，並可回到今天。
- 行事曆工具顯示完整月份，可切換上下月與回今天；點某天看明細；另列無日期待辦。
- 點排程項目開啟既有排程抽屜。
- 待辦操作後清單立即更新，失敗時顯示錯誤且輸入保留。

**Interface**

```text
GET /api/todos
200 {"ok":true,"today":"2026-11-06","timezone":"Asia/Taipei",
     "external_destination":null,
     "todos":[{"id":1,"content":"…","status":"open","due_at":"2026-11-06 09:00",
               "due_date":"2026-11-06","due_time":"09:00"}]}

POST /api/todos {"content":"…","due_at":"2026-11-07"}
201 {"ok":true,"id":2}
400 {"ok":false,"error":"…"}   內容空白或日期格式不合法

PATCH /api/todos/{id} {"status":"done"}
200 {"ok":true}                status 為 open、done、cancelled；已是該狀態也回 200
400 {"ok":false,"error":"…"}   status 不合法
404 {"ok":false,"error":"…"}   待辦不存在

GET /api/calendar?from=2026-11-01&to=2026-12-05
200 {"ok":true,"today":"2026-11-06","skipped_schedules":0,
     "items":[{"kind":"todo","id":1,"title":"…","date":"2026-11-06","time":"09:00"},
              {"kind":"schedule","id":3,"title":"…","date":"2026-11-07","time":"07:00"}]}
400 {"ok":false,"error":"…"}   日期不合法、from 晚於 to、或超過 42 天

GET /api/followups
200 {"ok":true,"followups":[{"id":1,"title":"…","next_run":"2026-11-06 15:30",
                             "attempt_count":2}]}
```

`GET /api/todos` 只回 `open` 待辦，上限 500 筆，依既有 `list_todos` 排序；上限沿用 `limit` 參數，超過時回應的 `truncated` 為 true。`external_destination` 在收件匣待辦目的地為外部工具時是 `todo_mcp_name`，否則為 null。`next_run` 是依 `scheduler.timezone` 轉換後的本地時間。無 store 時所有端點回 HTTP 503 與 `{"ok":false,"error":"…"}`，與記憶 API 相同。所有端點沿用設定路由的 same-origin 檢查。

**Failure modes**

- 讀取失敗：區塊顯示錯誤與重試按鈕，其他區塊不受影響。
- 503：總覽顯示服務未就緒，運行狀態區塊維持可用。
- 寫入失敗：顯示 API 的 `error`，新增表單保留輸入，列狀態不變。

**Acceptance criteria**

- `cargo test --lib settings::` 與 `cargo test --lib schedules::` 通過，涵蓋上方每個狀態碼、42 天邊界、舊格式 `due_at`、跨時區今天判斷、每分鐘 cron 的項目數。
- 瀏覽器確認新增、完成、復原、取消；Telegram 建立的待辦重新整理後出現。
- 1440、1024、390px 確認月曆與清單可用，無文件層級水平溢位。
- 1440×900 與 1024×768 時，兩頁月曆與日明細並排，六週可在首屏看完，長清單不撐高月曆；390px、放大與矮視窗時內容皆可捲動到達。
- 新增表單初始隱藏，頂部動作展開並聚焦，日期帶入選定日，可關閉、再次開啟並保留草稿，寫入失敗保留輸入。

**Scope boundaries**

- 範圍內：上述 API、總覽區塊、行事曆工具。
- 範圍外：`todos` schema、Telegram 與 MCP 待辦行為、排程建立、收件匣工具。

## Risks / Trade-offs

- [第 1 批尚未完成] 本提案依賴其外殼與路由 → 開工前先確認 `control-console-shell` 已 archive，否則先用 `/spectra-drift` 比對。
- [舊 due_at 格式未知] 資料庫內實際格式未檢查 → 不可解析者歸入未排日期，資料不遺失。
- [兩個入口同時操作] 網頁清單不輪詢，可能顯示過期資料 → `PATCH` 對已是目標狀態回 200，重複操作無害。
- [500 筆上限] 為估計值，未量測實際待辦數 → 超過時回 `truncated` 並顯示提示。
- [排程每日只顯示第一次] 一天多次的排程在月曆看起來只有一次 → 明細連到排程抽屜可看完整 cron。
