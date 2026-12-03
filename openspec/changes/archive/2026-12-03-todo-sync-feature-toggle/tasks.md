## 1. 設定

- [x] 1.1 落實 Requirement「External sync is off unless enabled」：Config 新增 `Features.TodoSync`，`domain/settings/registry.go` 以 `boolSetting` 註冊 `features.todo_sync`（一般設定），設定 DTO 判斷欄位是否存在、SaveConfig 缺欄位保留原值（比照 `heartbeat.enabled`，依 design.md「設定 key 與位置」）。驗證：單元測試涵蓋沒有列時為 false、存 true 讀回 true、PUT 缺 `features` 保留原值；暫存資料庫。

## 2. 後端閘門

- [x] 2.1 [after: 1.1] 落實 Requirement「Disabled sync does not run」：`services/todosync/runner.go` 每輪開始讀設定（依 design.md「後端每次使用時讀開關」），關閉或讀取失敗就跳過 `RefreshAll` 與 `RunOnce` 並照間隔等待。驗證：決定性單元測試（假設定與假 engine）涵蓋關閉時不呼叫、打開後下一輪呼叫、讀取失敗跳過。
- [x] 2.2 [after: 1.1] 落實 Requirement「Disabled sync API is refused」與「Disabled sync is hidden」的大腦工具部分：以一個中介層包住 `/api/todo-connectors`、`/api/todo-sync` 兩個路由群組（在 `RequireRunning` 之後），關閉回 409 `外部同步未開啟`；`services/mcp/todo_tools.go` 的 `TypeList` 與 `services/mcp/card.go` 的 `connectorLines` 在關閉時不帶連接器資訊。驗證：controller／router 測試涵蓋關閉時 `GET /api/todo-connectors`、`POST /api/todo-sync/run` 回 409 且不呼叫遠端、打開時照常；MCP 測試涵蓋關閉時 `TypeList` 與確認卡沒有連接器資訊；「Sync data is kept while disabled」以 repository 測試確認關閉再打開資料不變。

## 3. 控制台

- [x] 3.1 [after: 1.1] 落實 Requirement「Experimental features section」與「Disabled sync is hidden」的控制台部分：設定頁「系統」群組新增「實驗功能」區塊與 checkbox（文案照規格），隨設定表單儲存；控制台載入與 `settings` 即時事件時讀 `features.todo_sync`，控制自動化的 `外部同步` 項目與 `#automation-sync` 面板、待辦編輯器連接器參數區的顯示，關閉時若正停在外部同步面板就切回第一個項目；待辦編輯器遇到 409 當作沒有連接器。新增 JS 依 `docs/design/frontend.md` 的載入順序規則。驗證：`scripts/test-views.cjs` 新增情境——關閉時沒有外部同步項目與參數區、打開存檔後不重新載入就出現、checkbox 存檔送出 `features.todo_sync`。

## 4. 契約測試與文件

- [x] 4.1 [after: 2.2] 契約測試中會呼叫外部同步 API 的套件在開始前以設定 API 打開 `features.todo_sync`；新增情境斷言預設關閉時 `GET /api/todo-connectors` 回 409。`AGENTS.md` 外部同步段落補「受 `features.todo_sync` 控制、預設關閉」；`CHANGELOG.md` Unreleased 記一筆 Changed。驗證：`GOWORK=off` 跑契約測試全綠；人工檢視 AGENTS.md。

## 5. 整體驗證

- [x] 5.1 [after: 2.1, 2.2, 3.1, 4.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過。

## 6. 擁有者驗收

- [x] 6.1 [after: 5.1] 重啟後自動化沒有「外部同步」；到設定 → 實驗功能打勾存檔，外部同步出現且 `fxg_notion` 設定還在；取消勾選後再次消失。
