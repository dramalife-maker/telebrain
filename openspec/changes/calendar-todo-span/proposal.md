## Why

行事曆現在只把待辦放在截止日。待辦早就有開始時間（`start_at`，改成「進行中」沒填時會自動填當下），但行事曆、Mini App 都不看它。

例：T-60 12/15 開始做、12/18 截止，行事曆上只有 12/18 有它；12/15 到 12/17 看不出這幾天在做什麼。擁有者常提前開始，行事曆沒辦法回答「我現在手上在進行哪些事」。

擁有者 2026-12-16 決定（依序）：

1. 顯示方式：電腦版月曆用跨日長條；手機 Mini App 在選取日清單上方加「進行中」區塊。
2. 提前開始：待辦改成「進行中」時，若預定開始還沒到，開始時間改成實際開始的當下（不另存預定開始，不做資料遷移）。
3. 預定開始已過但還沒開始：畫灰色長條，並標示「該開始了」；手機的進行中區塊另列「該開始了」。
4. 已開始但沒有截止日：長條畫到今天，右端開放；手機顯示「第 N 天，沒有截止日」。只有預定開始、沒有截止日的未開始待辦，開始一過也同樣畫到今天（灰色＋該開始了）。
5. 逾期（截止已過、還沒完成）：長條延伸到今天，超過截止的那段標紅。

其餘情況照下面處理（擁有者看過、沒有異議）：預定開始還沒到 → 從開始到截止的灰色長條，不標「該開始了」；只有截止日 → 照舊放在截止日；已完成 → 照舊放在完成日；已取消 → 不顯示；兩個日期都沒有 → 照舊在「未排日期」。

原型示意：claude.ai 上的「行事曆待辦期間原型」（選項 1 跨日長條＋選項 3 進行中區塊）。

## What Changes

- **行事曆 API 回傳待辦的期間**：`GET /api/calendar`（Mini App 的 `/mini/api/calendar` 同一個 handler）對未完成的待辦改用「期間與查詢範圍有交集」來挑，每項多帶：
  - `span_start`、`span_end`：期間的起訖日（不截到查詢範圍，前端才知道長條有沒有接續）。
  - `open_end`：沒有截止日、畫到今天的長條為 true。
  - `overdue_from`：逾期段從哪天開始（截止日隔天，或開始日若更晚），沒逾期為 null。
  - `phase`：`in_progress`（進行中且有開始）、`planned`（未開始、預定開始還沒到）、`should_start`（未開始、預定開始已過）、`due_only`（沒有開始時間）。
  - `date` 仍給截止日，沒有截止日時給 `span_start`；`time` 仍是截止時間。已完成待辦照舊依截止日回傳（前端改用完成清單放在完成日，不變）；已取消不回傳。
- **期間怎麼算**（台灣日期，今天＝T）：
  - 有開始日 S、有截止日 D：S 到 D；D 早於 T 時延伸到 T，逾期段從 D 隔天（或 S，取較晚者）到 T。
  - 有 S、沒有 D：S 不晚於 T 時，S 到 T、`open_end` true；S 晚於 T 時，只有 S 這一天。
  - 沒有 S、有 D：只有 D 這一天（照舊）。
  - 都沒有：不回傳，留在「未排日期」。
  - 「預定開始已過」用時間比：開始時間不晚於現在（只有日期的開始當 00:00）。今天 18:00 才開始、現在 10:00 仍算 `planned`。
- **提前開始改成實際開始**：待辦從其他狀態改成「進行中」時，開始時間是空的或晚於現在，就改成現在的台灣時間（`YYYY-MM-DD HH:MM`）。所有改狀態的路徑（控制台、Mini App、MCP、待辦同步）都一樣。開始時間不晚於現在的照舊保留。
- **電腦版月曆**：
  - 每週一列；跨兩天以上的待辦畫成一條長條，跨週時在下一列接續，接續端畫成平的。
  - 顏色：進行中用 doing 藍；未開始（`planned`、`should_start`）用灰色；逾期段用逾期紅；`open_end` 的右端畫成開放（淡出）。`should_start` 的長條帶「該開始了」字樣。
  - 單天的待辦照舊是格子裡的小條。每格最多顯示的數量與「還有 n 項」照舊，長條也算在內。
  - 圖例加上「進行中期間」「未開始」「逾期」。
  - 右側選取日清單列出期間涵蓋該日的待辦，每項顯示 `M/D–M/D`（沒有截止日顯示 `M/D 起`）。
  - 類型篩選套用到長條。
- **Mini App 行事曆**：
  - 月／週格子上方（選取日清單之前）加「進行中」區塊，內容一律以今天為準：
    - 進行中的待辦：「第 N 天，還剩 M 天」；今天截止為「第 N 天，今天截止」；逾期為「第 N 天，逾期 K 天」（紅）；沒有截止日為「第 N 天，沒有截止日」。
    - 「該開始了」：未開始、預定開始已過的待辦，顯示預定開始日；逾期的加註「逾期 K 天」。
    - 兩者都沒有時不顯示這個區塊。
  - 選取日清單也列出期間涵蓋該日的待辦（標籤照舊：已完成／逾期／進行中／未開始）。
  - 格子的圓點只標有截止、開始、完成或排程的日子，不把期間內每天都標上，避免整排都是點。
- 文件：`docs/subsystems/console.md`、`docs/subsystems/telegram.md` 的行事曆段落；`CHANGELOG.md` 一句白話。

## Non-Goals

- 不另存「預定開始」；提前開始後原本的預定開始就不見了。
- 不改總覽（Overview）的一週列、今日清單、逾期欄。
- 不改待辦清單 API（`GET /api/todos`）與待辦列的顯示。
- 不在 Mini App 的編輯表單加開始時間欄位。
- 不做資料遷移；已經是「進行中」但開始時間在未來的舊資料不自動改，下次改成「進行中」時才套用。
- 不改排程在行事曆上的顯示。

## Impact

- Affected specs: daily-planning（MODIFIED: Calendar API、Month calendar、Calendar places done todos on their completion date）；todo-record（MODIFIED: Todo planned start）；mini-app-ui（MODIFIED: Mini App calendar tab）。
- Affected code:
  - `application/calendar/query/calendar.go`（依期間挑待辦、算期間欄位）、`controllers/calendar/controller.go`（回應欄位）。
  - `domain/todo/when.go`（`StartWhenBecomingDoing` 也取代晚於現在的開始）及其呼叫端 `application/todo/command/create_todo.go`、`update_todo.go`；確認 MCP 工具與待辦同步走同一條路。
  - `views/js/planning/calendar.js`、`views/css/pages.css`、`views/css/tokens.css`（長條樣式）。
  - `views/mini/calendar.js`、`views/mini/mini.css`（進行中區塊）。
  - `scripts/test-views.cjs`、`scripts/test-mini.cjs`、`contract-tests/`（行事曆相關）。
  - `docs/subsystems/console.md`、`docs/subsystems/telegram.md`、`CHANGELOG.md`。
- 不動資料庫結構。
