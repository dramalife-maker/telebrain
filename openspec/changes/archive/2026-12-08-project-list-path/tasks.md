## 1. 實作

- [x] 1.1 落實「project_list shows each project's path」（design「Decisions」）。驗證：單元測試涵蓋「Projects are listed with their paths」「No project」；工具說明列出欄位並含 send_file 一句。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] 更新 contract-tests 的 project_list 期望；契約測試（`GOWORK=off`）全綠；`CHANGELOG.md` Fixed 一句白話（AI 列專案時會一併看到資料夾路徑，傳檔案不用再猜路徑）；`make build`、`make test`、`make linter` 通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者請 AI 傳專案裡的檔案，AI 用 project_list 的路徑直接傳成功。（擁有者已驗收 2026-12-08）