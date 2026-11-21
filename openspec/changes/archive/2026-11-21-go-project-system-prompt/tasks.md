## 0. 同步

- [x] 0.1 在 go-rewrite 執行 `git merge main` 取得第四批契約測試（main 7c98eb3）。驗證：merge 無衝突；以 Go 執行檔跑第四批，16 個失敗與 proposal 一致。

## 1. 專案資料與 API

- [x] 1.1 [after: 0.1] 落實 Requirement「Project API parity」：對照 Rust 版 `src/db/` 的 projects 讀寫與 `/api/projects` handler，建立 domain／application（command／query，提交後發布事件）／repository／controllers，必要時新增 migration（以 go-sessions-schema 之後的 schema 為準）。驗證：application 與 repository table-driven 測試；`/api/projects` controller 測試；`Test_ProjectSwitch_RebindsAndClears` 不再回 404。

## 2. 指令與提示詞

- [x] 2.1 [after: 1.1] 落實 Requirement「Project switch and system prompt command parity」的 `/project` 部分：對照 Rust 版 `src/commands.rs`，實作 `/project switch <名稱>`／`none`、專案預設系統提示詞設定與清除，保留 agent、名稱錯誤不改 session，session 以專案路徑為工作目錄。驗證：指令解析測試；`Test_ProjectSwitch_*` 與 `Test_ProjectSystem_SetClearAndReject` 對 Go 執行檔通過。
- [x] 2.2 [after: 2.1] 落實同一 Requirement 的 `/system` 與兩層注入部分：thread 系統提示詞設定、覆寫、清除，設定時立即送到 live session；新建與重建 session 依 Rust 版順序收到專案與 thread 兩層。驗證：大腦單元測試；`Test_System_SetOverwriteClearAndSend` 對 Go 執行檔通過；新 session 的兩層注入以大腦單元測試涵蓋（`Test_SystemPrompt_FreshSessionReceivesLayers` 經 `/task` 開 topic，改由 `go-task-close-topics` 驗收）。

## 3. 整體驗證

- [x] 3.1 [after: 2.2] `make test`、`make linter`、`make wire` 通過；契約測試第一到三批與第四批的 6 個專案／提示詞測試以 Go 執行檔連跑兩次全綠，且 `contract-tests/` 無修改；回報第四批剩餘失敗應只有 `/close`、`/task` 的 9 個與 `Test_SystemPrompt_FreshSessionReceivesLayers`。
