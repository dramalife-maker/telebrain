## 1. 實作

- [x] 1.1 建立待辦 API 接受選填 `status`（open／doing，其他 400，省略為 open）（design「Decisions」API）。驗證：controllers／application 測試三種情況。
- [x] 1.2 [after: 1.1] 落實修改後的「Quick add todo」：表單版面與預設值、鍵盤、草稿、錯誤、參數類型開編輯視窗（design「Decisions」，照 prototype.png）。驗證：情境「Form submits all fields」「Enter does not submit」「Failure keeps the draft」「Type with params opens the editor」與既有「Add for a selected day」的 test-views 斷言。

## 2. 整體驗證

- [x] 2.1 [after: 1.2] 契約測試（`GOWORK=off`）全綠；`make build`、`make test`、`make linter`、`node scripts/test-views.cjs` 通過；`CHANGELOG.md` Changed 一句白話（右下角新增待辦改成表單，可直接填狀態、類型、開始、期限與內文）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者用右下角新增待辦建一筆進行中、有期限與內文的待辦，畫面與原型一致。