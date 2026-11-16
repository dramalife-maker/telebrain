## Why

第 1 批的總覽只有運行狀態，操作者仍沒有理由每天打開。待辦與排程資料已存在，但網頁看不到也不能操作，因此要讓總覽回答「今天要做什麼」，並提供月曆看後續安排。

## What Changes

- 總覽主區新增今日清單：本機待辦分為逾期、今天、未排日期（預設收合）。
- 總覽新增迷你月曆，點某天後今日清單改列該日項目。
- 總覽新增「agent 進行中」，唯讀列出進行中的 followups。
- 新增「行事曆」工具：完整月曆、選定日明細、無日期待辦。頂層導覽變成總覽、行事曆、排程、資料、設定。
- 待辦可在網頁新增、完成、取消，可指定日期；完成或取消後可立即復原。
- 月曆合併本機待辦與進行中排程；重複排程展開到範圍內每個實際執行日，已過去的不顯示。
- 收件匣待辦目的地為外部工具時，清單下方註明去處。
- 總覽與行事曆的頂部列主要動作為「新增待辦」。
- 桌面總覽與行事曆改為左側大月曆、右側今日／選定日明細；運行狀態縮為摘要，清單獨立捲動，未排日期預設收合，新增表單按需展開，以減少整頁捲動。
- 新增 `GET /api/todos`、`POST /api/todos`、`PATCH /api/todos/{id}`、`GET /api/calendar`、`GET /api/followups`。

## Capabilities

### New Capabilities

- `daily-planning`: 今日清單、月曆、待辦操作、agent 進行中，以及對應的 HTTP API。

### Modified Capabilities

- `desktop-app-shell`: 頂層工具由 4 項增為 5 項，加入行事曆。

## Impact

- 前置條件：`control-console-shell` 必須先完成並 archive，本變更的 `App-level tools` 以其結果為基礎。
- 程式碼：`src/settings/page.html`、`src/settings/handlers.rs`、`src/settings/tests.rs`、`src/schedules.rs`。
- 資料庫：沿用 `todos`、`schedules`、`followups`，schema 不變。
- 相依：無新增套件。
