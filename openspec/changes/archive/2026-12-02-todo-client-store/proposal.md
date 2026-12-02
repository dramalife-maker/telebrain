## Why

控制台前端把同一筆待辦存成好幾份：`planningTodos`（`GET /api/todos`）、`overviewCompletedTodos`（`GET /api/todos/completed`）、`planningCalendarItems`、`overviewCalendarItems`（`GET /api/calendar`），另外用 `_localStatus` 在本地改狀態。各份欄位不一致、更新不同步，已造成：右鍵「編輯」缺開始時間（todo-detail-api 修補）、改成進行中後看不到後端自動補的開始時間、總覽已完成項改回未完成後那一列先消失。擁有者 2026-12-02 決定先處理前端資料層；總覽與行事曆合併暫不動。

## What Changes

- 新增前端待辦資料層（例如 `views/js/planning/todo-store.js`）：依 id 存每筆待辦的唯一一份完整資料。三支清單 API 與日曆 API 的待辦、`GET /api/todos/{id}` 取回的資料都寫進這份；日曆與各清單只保留 id（日曆另留日期與時間），畫面一律從資料層取欄位。
- 寫入（PATCH、POST）成功後，以 `GET /api/todos/{id}` 取回該筆並更新資料層，不再用 `_localStatus` 或在本地拼欄位；各畫面依資料層重畫。
- `todos` 即時事件照舊觸發重新讀取，結果寫進資料層。
- 介面與互動不變（版面、文字、復原提示、鍵盤焦點行為照舊）。
- `docs/design/frontend.md` 補上資料層的檔案、載入順序與使用規則。

## Non-Goals

- 總覽與行事曆合併、分頁重排（等更多使用者回饋）。
- 排程、收件匣等其他資料的資料層（之後依成效再決定）。
- 後端 PATCH 改成只更新有帶欄位（另案）。
- 總覽勾選框取消勾選回到原狀態（擁有者未決定）。

## Impact

- 影響規格：`daily-planning`。
- 影響程式：`views/js/planning/*.js`、`views/js/app.js`、`views/index.html`（載入順序）、`scripts/test-views.cjs`、`docs/design/frontend.md`。後端不改。
