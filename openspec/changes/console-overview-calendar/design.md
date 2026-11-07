## Context

前端在 `src/static/`，規則見 `docs/design/frontend.md`。總覽與行事曆目前共用 `js/planning/` 的大月曆與今日清單，`overview.js` 用 `planningTodos` 與 `_localStatus` 處理列上的 Undo。

`todos.status` 的 CHECK 只允許 `open`、`done`、`cancelled`。SQLite 不能修改 CHECK，要重建資料表。沒有其他資料表以外鍵參照 `todos`（`schema.sql` 搜尋不到 `REFERENCES todos`）。`apply_schema` 在每次連線時執行，既有慣例是 `ensure_column` 這類可重複執行的補欄位函式。

讀取待辦的地方：`GET /api/todos`、`GET /api/calendar` 都用 `list_todos(Some("open"), ...)`，`mytodo_list` 預設 `open`。若只新增狀態，`doing` 的待辦會從這三處消失。

MCP 工具名稱另有固定清單（`src/mcp/tools.rs` 內含 `mytodo_cancel` 的陣列），新工具必須一併加入。

## Design Source

- 來源：Design 畫布定案畫板，2026-11-07 匯出至 `docs/design/mockups/`；規則見 `docs/design/console.md` 第 1～4 節
- 快取：`.spectra/design-cache/console-overview-calendar/`（`ComboOverview.dc.html`、`ComboCalendar.dc.html`、`MobileOverview.dc.html`、`console.md`）

| 項目 | 值 |
|---|---|
| 週列區塊 | `padding: 20px 28px 0`，`gap: 10px`，標題 22px／600 |
| 日按鈕 | `min-height: 64px`，`padding: 10px 12px`，圓角 8px，`gap: 4px`；選定底 `#18181B` 字 `#FFFFFF`，未選底 `#FFFFFF` 字 `#3F3F46` 框 `#E4E4E7` |
| 主區 | `padding: 20px 28px 28px`，`gap: 24px`，`flex-wrap: wrap` |
| 分欄 | `flex: 999 1 640px`，`grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr))`，`gap: 20px` |
| 欄標題 | 13px／600；逾期字 `#B42318` |
| 待辦列 | 底 `#FFFFFF`，框 `#E4E4E7`，圓角 8px，`padding: 10px 12px`，`gap: 10px`；勾選框 16px |
| 右欄 | `flex: 1 1 280px`，`max-width: 340px`，`gap: 20px`，左框 `#E4E4E7`，`padding-left: 24px` |
| 月曆格 | `min-height: 104px`，`padding: 6px 8px`，圓角 8px，`gap: 3px` |
| 色條 | 12px，`line-height: 18px`，`padding: 0 6px`，圓角 4px，左框 3px，單行省略 |
| 快速新增按鈕 | 高 44px，`padding: 0 18px`，圓角 999px，底 `#18181B`，`box-shadow: 0 6px 18px rgba(0,0,0,0.18)`，位於運行資訊標籤上方 |
| 快速新增卡片 | 寬 340px，`max-width: calc(100vw - 32px)`，圓角 12px，`padding: 14px`，`gap: 10px`，`box-shadow: 0 12px 32px rgba(0,0,0,0.14)` |
| 底部提示 | 水平置中，`bottom: 24px`，底 `#18181B`，圓角 8px，13px，`padding: 10px 10px 10px 16px`，`gap: 16px` |

待辦狀態顏色見 `console.md` 第 4 節的狀態表。

## Goals / Non-Goals

**Goals:**

- 總覽與行事曆符合定案版型，1440／1024／390 都可操作
- `doing` 在網頁、API、大腦三處一致，且不讓任何待辦從清單消失
- `todos` 重建後資料完全保留

**Non-Goals:**

- 手機版「點進去／返回」：`console.md` 第 6 節列為尚未設計
- 收件匣、排程、情境頁的內容改版
- 待辦內容或日期的編輯

下列設計元素本變更不做，已指定後續變更：

| 元素 | 後續變更 |
|---|---|
| 總覽右側的收件匣入口、導覽的收件匣數量 | `console-inbox` |
| 行事曆右欄內的排程詳情（本次沿用排程抽屜） | `console-schedules` |
| 排程頁右下角「＋ 新增排程」 | `schedule-nl-create` |

## Decisions

### 重建 todos 資料表放寬 CHECK

`schema.sql` 的 CHECK 加入 `doing`。`apply_schema` 新增 `ensure_todos_allow_doing`：讀 `sqlite_master` 的建表語句，已含 `doing` 就略過；否則在單一交易內建立 `todos_new`、複製全部欄位、刪除舊表、改名。保留 `id` 與時間欄位。

替代方案：`doing` 另存欄位。不用重建表，但狀態變成兩個欄位，所有查詢都要同時判斷。

### open 與 doing 都算未完成

`UserDataStore` 新增 `list_active_todos(limit)`，以 `status IN ('open', 'doing')` 查詢。`/api/todos`、`/api/calendar` 與 `mytodo_list` 的預設都改用它。`mytodo_list` 的 `status` 接受 `active`（預設）、`open`、`doing`、`done`、`cancelled`、`all`。

### 新增 mytodo_start 工具

`mytodo_start` 比照 `mytodo_complete` 走 `set_todo`，訊息為「已開始」。工具名稱加入 `src/mcp/tools.rs` 的固定清單，大腦說明若列舉待辦工具也要同步。

### 行事曆 API 回傳已完成

`/api/calendar` 的待辦項目新增 `status`，範圍內的 `open`、`doing`、`done` 都回傳，`cancelled` 不回傳。查詢 `done` 使用專用方法並依 `due_at` 篩選日期，不受 `TODO_LIST_LIMIT` 的最新資料順序影響。

### 總覽週列以週一開始

依設計稿，總覽週列是週一至週日，資料用 `GET /api/calendar` 取該週；行事曆維持週日開始。選定今天以外的日期時，逾期欄隱藏，並顯示「回到今天」。

### 狀態控制分工

行事曆明細的狀態按鈕依 `open → doing → done → open` 循環。總覽的勾選框：未完成勾選為 `done`，取消勾選回 `open`。兩處都不用確認框。

### 取消按鈕與復原提示

每列保留文字按鈕「取消」，滑鼠移上或鍵盤聚焦時顯示，`hover: none` 的裝置常駐。完成、取消、快速新增共用底部提示，6 秒後消失。復原把待辦改回操作前的狀態，快速新增的復原改為 `cancelled`。同時只保留最新一則提示。

### 快速新增取代頁內表單

右下角按鈕在總覽與行事曆顯示，卡片含內容、日期選項（今天、明天、選定日、沒有日期）。內容用 `textarea`：Enter 送出、Shift+Enter 換行、Esc 關閉。刪除頁面操作列的 `#add-todo-action`、`#overview-add-todo`、`#calendar-add-todo`。關閉後保留草稿；失敗時保留輸入，錯誤顯示在卡片內。

### 設定模式原因改在總覽頁首

移除總覽的 `.overview-status`。`mode` 為 `setup` 且 `reason` 非空時，總覽頁首顯示原因；版本與已運行時間只由運行資訊標籤顯示。

## Implementation Contract

**行為**

| 動作 | 結果 |
|---|---|
| 行事曆點狀態按鈕 | `open → doing → done → open`，失敗時保留原狀態並顯示錯誤 |
| 總覽勾選 | 變 `done`，出現提示「已完成『…』」與復原 |
| 復原 `doing` 待辦的完成 | 回到 `doing` |
| `doing` 且過期 | 紅色逾期樣式，保留 ◐，列在逾期欄 |

**介面**

```json
GET /api/calendar → items: [
  { "kind": "todo", "id": 1, "title": "…", "date": "2026-11-07", "time": null, "status": "doing" },
  { "kind": "schedule", "...": "既有欄位不變" }
]
PATCH /api/todos/{id} → status: open | doing | done | cancelled
```

```text
mytodo_list(status?: active | open | doing | done | cancelled | all)
mytodo_start(todo_id)
```

**失敗模式**

- `PATCH` 失敗：列維持原狀態，顯示錯誤，不出現復原提示。
- 復原失敗：提示改顯示錯誤，列維持目前狀態。
- 資料表重建失敗：交易回滾，`apply_schema` 回傳錯誤，舊資料不變。

**驗收**

- `cargo fmt --check`、`cargo test`、`cargo clippy --all-targets`、`node scripts/test-control-panel.cjs`
- 舊 schema 資料庫的 migration 測試：所有列、`id`、時間欄位不變，重跑不重複重建
- 真實後端以 1440／1024／390 檢查兩頁，對照設計稿，無水平溢出、無 console 錯誤

**範圍**

- 包含：上述 API、MCP、資料表、總覽、行事曆、快速新增、復原提示與對應測試、文件更新。
- 不包含：Goals / Non-Goals 列出的項目；Telegram 指令變更（大腦透過 MCP 工具操作）。

## Risks / Trade-offs

- [重建正式資料表失敗或遺失資料] → 交易內執行、先以舊 schema 副本測試，實際重啟前先備份 `telebrain.db`
- [回滾到舊版時 `doing` 違反舊 CHECK] → 舊版的 `apply_schema` 不重建表，CHECK 維持放寬，舊程式查不到 `doing`；回滾前先把 `doing` 改回 `open`
- [總覽資料來自兩個 API，互相不一致] → 同一次重新整理併發取得，任一失敗顯示錯誤
- [移除新增表單後，既有瀏覽器測試大量失效] → 依任務逐批改寫，斷言改對快速新增
- [右下角按鈕、運行資訊標籤、底部提示在 390 寬度重疊] → 驗收時檢查，提示置中且在按鈕上方

## Migration Plan

1. 停止 telebrain，備份 `telebrain.db`（含 `-wal`、`-shm`）。
2. 啟動新版，`apply_schema` 自動重建 `todos`。
3. 確認待辦筆數與重建前相同。

回滾：把 `doing` 改回 `open` 後還原程式；必要時還原備份。
