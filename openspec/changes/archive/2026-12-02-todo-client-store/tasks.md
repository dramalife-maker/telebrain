## 1. 資料層

- [x] 1.1 新增 `views/js/planning/todo-store.js`（依 `docs/design/frontend.md` 的載入順序規則放在使用它的檔案之前）：依 id 存完整待辦；提供寫入（清單、日曆、單筆）、依 id 取、依條件列出（未完成、某日到期、某日完成）、`reload(id)`（呼叫 `GET /api/todos/{id}`）。404 時移除該筆。驗證：test-views 以頁面內呼叫驗證寫入後取得的欄位完整、`reload` 更新欄位、404 移除。

## 2. 改用資料層

- [x] 2.1 [after: 1.1] 落實 Requirement「Console keeps one copy of each todo」：`calendar.js`、`overview.js`、`todos.js` 改從資料層取待辦；日曆與各清單只保留 id（日曆另留日期、時間）；移除 `_localStatus` 與 `findPlanningTodo` 的拼物件、`rememberOverviewCompleted` 的本地拼欄位；PATCH、POST 成功後 `reload(id)` 再重畫。`todos` 即時事件的重讀結果寫進資料層。版面、文字、復原提示、鍵盤焦點行為不變。驗證：既有 test-views 全過（只允許調整假資料路由，不放寬斷言）；新增規格三個情境。

## 3. 文件

- [x] 3.1 `docs/design/frontend.md` 補資料層的檔案位置、載入順序與「待辦欄位一律從資料層取」的規則。

## 4. 整體驗證

- [x] 4.1 [after: 2.1, 3.1] `make build`、`make test`、`make linter` 通過；`scripts/test-views.cjs` 全過；契約測試一輪全綠（`GOWORK=off`）。
