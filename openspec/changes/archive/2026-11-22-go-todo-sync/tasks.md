## 1. connector 與參數

- [x] 1.0 補齊 Requirement「Sync writes are safe under concurrency」依賴的資料庫約束：比對 `go-db-cleanup` 後的實際 schema 與 DBA 第二次審查的約束清單，缺的以新 migration（改名舊表重建 helper）補上，孤兒與不合格資料依 `go-db-cleanup` 的清理規則處理。清單如下：
  - `todo_connectors`：`enabled IN (0,1)`；`create_args`、`status_map`、`params` 必須 `json_valid`，且 `params` 為 array；`update_args` 為 NULL 或 `json_valid`；`(update_tool IS NULL) = (update_args IS NULL)`。
  - `todo_sync_settings`：`id = 1`；`interval_hours BETWEEN 1 AND 24`。
  - `todos`：`status IN ('open','doing','done','cancelled')`；`params` 為 NULL 或 `json_valid`。
  - `todo_sync_links`：`active IN (0,1)`；`active = 0 OR (external_id IS NOT NULL AND external_id <> '')`；`last_push_at` 為 `+08:00` 格式；保留每個待辦至多一筆 active 的部分唯一索引。
  - `todo_sync_runs`：`started_at`、`ended_at` 為 `+08:00` 格式。
  驗證：migration 測試涵蓋每條約束擋下不合格資料、既有資料保留、`foreign_key_check` 無輸出、重跑不變；在 telebrain-go `telebrain.db` 暫存副本上驗證（用完即刪）。
- [x] 1.1 [after: 1.0] 確認 `go-db-cleanup` 已 commit；在 go-rewrite 執行 `git merge main`；落實 Requirement「Connector and parameter parity」：對照 Rust 版 `src/db/todo_sync.rs`、`src/settings/handlers.rs`、`src/mcp/tools.rs` 與 `openspec/specs/{todo-sync-connectors,todo-connector-params}`，建立 connector 與參數的 domain／application（提交後發布事件）／repository／controllers 與 MCP 參數工具；更新時以 `Updates(map)` 或 `Omit` 保留未帶的 token；API 不回傳 token。驗證：驗證規則與佔位符解析的 table-driven 測試；token 保留與 URL 變更清除測試；`Test_TodoConnectors_APIAndParams` 對 Go 執行檔通過。

## 2. 同步引擎

- [x] 2.1 [after: 1.1] 落實 Requirement「Sync engine parity」與「Sync writes are safe under concurrency」：對照 Rust 版 `src/todo_sync/engine.rs` 實作同步引擎、外部 MCP 用戶端、排程與手動觸發、狀態；寫回規則、單一執行旗標、外鍵錯誤處理、去除機密依 proposal；背景任務接上共用關閉流程。驗證：以假外部 MCP 伺服器測試建立、更新（hash 變更才推）、缺參數暫停、外部 id 擷取；並發手動觸發被拒；推送期間刪除待辦只記警告；`last_error` 不含 token；`Test_TodoSync_RunPushAndHold` 對 Go 執行檔通過。

## 3. 整體驗證

- [x] 3.1 [after: 2.1] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到七批以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改。
