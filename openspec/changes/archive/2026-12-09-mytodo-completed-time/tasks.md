## 1. 實作

- [x] 1.1 落實「Todo tools expose completion time」（design「Decisions」）：formatTodoLine 加完成時間、`mytodo_completed` 工具與註冊、done 排序、工具說明。驗證：單元測試與 repository 測試涵蓋「Completed today is visible」「Done list keeps the newest completions」「Range too long」、to 省略、無結果、工具清單（同事群組不含）。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] 契約測試（`GOWORK=off`）全綠；`CHANGELOG.md` Fixed 一句白話（AI 列待辦時看得到完成時間，也能直接查某天完成了哪些待辦）；`make build`、`make test`、`make linter`、`make wire` 通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者請 Telebrain 列出今天完成的待辦，#42 這類項目會被列出。