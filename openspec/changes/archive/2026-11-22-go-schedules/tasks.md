## 0. 同步

- [x] 0.1 確認 `go-db-hardening` 已 commit 到 go-rewrite（本份的 migration 依賴其交易式執行器）後，在 go-rewrite 執行 `git merge main` 取得第五批契約測試（main a10f87d）。驗證：merge 無衝突；以 Go 執行檔跑第五批，6 個失敗與 proposal 一致。

## 1. 排程資料

- [x] 1.0 [after: 0.1] 落實 Requirement「Schedule tables are rebuilt safely」的 helper 部分：交易式執行器下 `PRAGMA foreign_keys=OFF` 在交易內無效，因此在 `cmd/rdbms/migrate/files/helper.go` 新增「改名舊表重建」helper，在執行器的交易內、外鍵開啟狀態下運作：先檢查沒有任何資料表的外鍵參照目標表（掃 `pragma_foreign_key_list`，有就回錯誤、不重建），再把舊表改名為 `*_legacy`、建立新表、`INSERT...SELECT` 搬資料（含轉換與孤兒清理）、DROP 舊表，若舊表是 AUTOINCREMENT 則把 `sqlite_sequence` 高水位帶到新表，最後跑 `PRAGMA foreign_key_check`，有結果就回錯誤讓整個交易回滾。被其他表參照的父表之後若要重建，需另做不包交易的 migration 模式，不在本份範圍。驗證：測試重建無子表的表時資料保留、sequence 高水位保留；目標表被參照時 helper 拒絕；`foreign_key_check` 有違規時整批回滾。
- [x] 1.1 [after: 1.0] 落實 Requirement「Schedule data and tool parity」的資料部分與 Requirement「Schedule tables are rebuilt safely」的 schema 部分：用 1.0 的 helper 重建 `schedules`、`followups`、`doc_downloads`，`id` 改 `AUTOINCREMENT`，`chat_id`／`message_thread_id` 改 INTEGER，所有時間欄位轉為 `+08:00` 並以 CHECK 鎖住格式，`kind`、`status`、`sphere`、`last_result` 與布林欄位加 CHECK，沒有對應資料表的 `template_id` 移除（先確認 Rust 與 Go 都沒有讀寫），到期部分索引的 WHERE 與到期查詢一致；再對照 Rust 版 `src/db/` 的 schedules 讀寫與 `src/scheduler.rs` 的規則計算，建立 domain（規則、下次執行時間、到期、生命週期）、application（command／query，提交後發布事件）、repository。驗證：規則計算、到期與生命週期的 table-driven 測試（使用可注入的時鐘，時區比照 Rust 版）；repository 測試；migration 測試以 Rust 格式（UTC 無時區、TEXT chat_id）的資料執行後，資料保留且時間正確轉換、重跑不變、`foreign_key_check` 無輸出。

## 2. 介面

- [x] 2.1 [after: 1.1] 落實同一 Requirement 的 MCP 與 HTTP 部分：8 個 `schedule_*` 工具與 5 組 `/api/schedules` 路由，參數、JSON、狀態碼與文字比照 Rust 版 `src/mcp/tools.rs`、`src/settings/handlers.rs`。驗證：controller 與 MCP 工具單元測試；`Test_Schedule_CreateValidation`、`Test_Schedule_NextRunAndPreview`、`Test_Schedule_SummaryGetDeleteFilter`、`Test_Schedule_PauseResumeAndLifecycle` 對 Go 執行檔通過。

## 3. 排程器

- [x] 3.1 [after: 2.1] 落實 Requirement「Scheduler execution parity」：`services/scheduler` 背景任務依 `poll_interval_seconds` 輪詢並接上共用關閉流程；靜態原文送出、agent 排程經目錄 agent 執行、不保存 run 紀錄與 session、失敗經聊天回報、記錄結果；`schedule_execute` 立即執行不推進生命週期；到期查詢依 `next_run, id` 排序，觸發前以條件式 UPDATE（`WHERE id=? AND status='active' AND paused_at IS NULL AND next_run=?`）認領，`RowsAffected == 1` 才執行，重啟與並發都不重複觸發；清理流程保留最近 10000 筆 `audit_log`；agent 排程的權限請求依 Rust 版 `src/permissions.rs` 的 Schedule 觸發規則判斷（比照 `go-task-close-topics` 的 Chat 觸發閘門）。驗證：權限判斷 table 測試涵蓋 Schedule 觸發 × 專案唯讀／可寫 × 動作種類；以可注入的時鐘與假後端測試依時間觸發與失敗回報；兩個排程器並發 tick 同一筆到期排程只執行一次；audit log 清理測試；`Test_Schedule_ExecuteStaticAndAgent`、`Test_Schedule_FailureReportedAndOutcomeRecorded` 對 Go 執行檔通過。

## 4. 整體驗證

- [x] 4.1 [after: 3.1] `make test`、`make linter`、`make wire` 通過；從乾淨匯出（`git archive HEAD`）建置成功；契約測試第一到五批中已完成搬移的部分以 Go 執行檔連跑兩次全綠（第四批若 `go-task-close-topics` 尚未完成，其 10 個測試除外），且 `contract-tests/` 無修改。
