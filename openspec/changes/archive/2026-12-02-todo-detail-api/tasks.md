## 1. 後端

- [x] 1.1 落實 Requirement「Todo detail API」：`routers/console.go` 的 `/todos` 群組加 `GET /:id`，controller 用既有的應用層 `GetTodo`（`application/todo/query`），回應用 `dto.NewTodo`。驗證：單元測試涵蓋已完成且有開始的待辦欄位完整、404、400、非執行模式；契約測試對 Go 執行檔驗證完成待辦的 GET 帶開始日期與時間。

## 2. 前端

- [x] 2.1 [after: 1.1] 落實 Requirement「Todo editor loads the current todo」：`openTodoEditor` 改為先 `GET /api/todos/{id}` 再填欄位（含開始、到期、類型、參數、完成時間、來源）；載入中避免重複開啟、失敗不開並顯示錯誤；存檔比對基準改用取回的資料。右鍵選單、點標題、總覽與日曆的入口都走這條。`findPlanningTodo` 的拼物件只留給選單本身用（狀態、類型），並補查 `overviewCompletedTodos`。驗證：test-views 新增「總覽已完成待辦按右鍵編輯，開始日期與時間正確」「只改標題存檔，PATCH 只帶 title」「載入失敗不開編輯器」，並調整既有編輯器情境的路由假資料。

## 3. 整體驗證

- [x] 3.1 [after: 1.1, 2.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；test-views 通過；契約測試一輪全綠（`GOWORK=off`）。
