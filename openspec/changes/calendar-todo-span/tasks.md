## 1. 開始時間

- [x] 1.1 `domain/todo/when.go`：改成「進行中」時，開始時間空的或晚於現在都換成現在的台灣分鐘；不晚於現在的保留。確認控制台、Mini App、MCP、待辦同步改狀態都經這裡。驗證：「Starting early replaces a later planned start」「Existing start is kept」「Starting fills an empty start」。

## 2. 行事曆 API

- [x] 2.1 `domain/todo`（或 `application/calendar`）：依開始、截止、狀態、現在算出期間（`span_start`、`span_end`、`open_end`、`overdue_from`、`phase`）。驗證：期間表格測試，涵蓋本提案 What Changes 的每種情況、開始晚於截止的逾期待辦、今天稍晚才開始的待辦。
- [x] 2.2 [after: 2.1] `application/calendar/query/calendar.go`：未完成待辦改用期間與查詢範圍有交集來挑，已完成照舊；`controllers/calendar/controller.go` 帶出新欄位，`date` 沒有截止日時給 `span_start`。驗證：「Span crosses the range start」「Doing todo started early」「Overdue todo extends to today」「Started todo without due date」「Planned start in the future」、原有情境不變。
- [x] 2.3 [after: 2.2] 契約測試（`GOWORK=off`）補行事曆的期間欄位。

## 3. 電腦版月曆

- [x] 3.1 [after: 2.2] `views/js/planning/calendar.js`：每週一列畫跨日長條，跨週接續；顏色依 `phase` 與逾期段；`open_end` 右端開放；`should_start` 帶「該開始了」；每格數量與「還有 n 項」把長條算進去；類型篩選套用到長條。驗證：「Bar spans from start to due」「Bar continues into the next week」「Should-start bar is gray and labelled」「Open-ended bar stops at today」「Overdue part is red」。
- [x] 3.2 [after: 3.1] 右側選取日清單列出涵蓋該日的待辦與 `M/D–M/D`；圖例加三項。驗證：「Side column lists covering todos」。
- [x] 3.3 [after: 3.1] `pages.css`／`tokens.css` 長條樣式，390px 寬沒有整頁橫向捲動。`scripts/test-views.cjs` 補測試。

## 4. Mini App

- [x] 4.1 [after: 2.2] `views/mini/calendar.js`：格子上方的「進行中」區塊（以今天為準），進行中的天數文字、「該開始了」清單、沒有內容時不顯示。驗證：「In-progress block counts the days」「Should-start list」「No block when nothing is in progress」。
- [x] 4.2 [after: 4.1] 選取日清單列出涵蓋該日的待辦；圓點只標有截止、開始、完成或排程的日子。`scripts/test-mini.cjs` 補測試。驗證：「Selected day lists covering todos」。

## 5. 文件與整體驗證

- [x] 5.1 [after: 3.3, 4.2] `docs/subsystems/console.md`、`docs/subsystems/telegram.md` 行事曆段落；`CHANGELOG.md` 一句白話。
- [x] 5.2 [after: 5.1] `make test`、`make linter` 在 Linux 與 Windows 全綠。

## 6. 合併後修正

- [x] 6.1 長條標題不攔截點擊。驗證：「Pressing a date under a bar title selects that date」，用 Playwright 的 `.click()` 或滑鼠座標點格子正中央，不可派送事件或 `force`。
- [x] 6.2 同一週的長條列數一致。驗證：「Bars are not cut within a week」，1280×720 與 1440×1000 各一次；每格最多 3 條的既有規則不變。
- [x] 6.3 改狀態後重讀月曆時若已換月份，舊月份的結果不蓋掉新月份。驗證：延遲舊月份回應、期間換月的測試。
- [x] 6.4 `CHANGELOG.md` 行事曆那句移到 `[Unreleased]`；`views/mini/mini.css` 黏在同一行的規則斷行。
- [x] 6.5 [after: 6.1, 6.2, 6.3, 6.4] `make test`、`make linter`、`test-views`、`test-mini` 整輪全綠。
