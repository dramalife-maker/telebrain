## 1. 對照表與同步一輪

- [x] 1.1 符合「Sync links」與「Sync run」：新增對照表；實作一輪同步（目標連接器判定、無對照且 open/doing 才建立、已對照以參數雜湊判斷是否更新、狀態對應 null 不推、改類型時舊對照停用並在新連接器建立、單筆失敗記錄且下一輪重試、不阻塞本地操作）。驗證：以本機假 MCP 伺服器的測試涵蓋全部 scenario，`cargo test` 全過。

## 2. 排程、API 與狀態

- [x] 2.1 [after: 1.1] 符合「Sync schedule and manual run」與「Sync status」：啟動後 5 分鐘首輪、之後每 interval_hours 小時（每次等待時重讀設定）、同時只跑一輪、收工時停止等待；`POST /api/todo-sync/run`（202／409）與 `GET /api/todo-sync/status`。驗證：src/settings/tests.rs 與引擎測試涵蓋 scenario（時間以可注入的時鐘或縮短間隔測試），`cargo test` 全過、`cargo fmt --check`、`cargo clippy` 無新 warning。

## 3. 設定頁狀態

- [x] 3.1 [after: 2.1] 符合「Sync status in the external sync group」：「外部同步」分組顯示每個連接器的上次同步時間、成功與失敗數、最後錯誤、待重試數，以及 `立即同步`（同步中狀態、409 提示、結束後刷新）。驗證：scripts/test-control-panel.cjs 新增測試涵蓋兩個 scenario（mock API），`node scripts/test-control-panel.cjs` 全過。