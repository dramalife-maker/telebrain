## 1. 心跳

- [x] 1.1 落實 Requirement「Heartbeat parity」：對照 Rust 版 `src/heartbeat.rs`、`openspec/specs/{heartbeat,heartbeat-checklist-tools}`，實作心跳 tick（間隔、活躍時段、`HEARTBEAT.md`、忙碌略過、共用主 session、`HEARTBEAT_OK` 抑制、無佔位、失敗只記日誌）、三個清單工具、預設 briefing，以及 `TELEBRAIN_TEST_TICK_TRIGGERS` 的心跳路由（與背景計時器同一函式，路徑照 README）。驗證：以可注入時鐘與假 agent 的單元測試；全部 `Test_Heartbeat_*`、`Test_HeartbeatTools_*` 對 Go 執行檔通過，其中 7 個原本空轉通過的測試需確認走過真的 tick（例如在回報附上 tick 路由回傳的略過原因）。

## 2. 追蹤

- [x] 2.1 對照 Rust 版追蹤模組與 `openspec/specs/async-mcp-followup`，落實 Requirement「Followup parity」：`followup_*` 工具、到期執行短命 agent、重排與放棄、完成只通知最終結果、`/api/followups`；到期以條件式 UPDATE 認領。驗證：兩個 tick 並發只執行一次的決定性測試；全部 `Test_Followup_*` 對 Go 執行檔通過。

## 3. 小修

- [x] 3.0 `send_file` 改為先檢查路徑是否在已註冊專案內，再檢查檔案是否存在，避免從錯誤訊息分辨專案外路徑是否存在；錯誤文字維持與 Rust 相同（若 Rust 順序不同，以「不洩漏專案外存在性」為準並在回報說明）。驗證：專案外不存在與專案外存在的路徑回相同錯誤；`Test_SendFile_*` 維持綠。

## 4. 整體驗證

- [x] 3.1 [after: 1.1, 2.1, 3.0] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到十批以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。
