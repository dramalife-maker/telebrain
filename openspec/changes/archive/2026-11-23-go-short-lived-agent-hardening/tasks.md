## 1. 實作

- [x] 1.1 落實 Requirement「Followups respect the chat allow-list」：`followup_add` 經過的 command 套用共用的允許清單 guard。驗證：未允許的聊天被拒且未寫入、主場聊天成功。
- [x] 1.2 落實 Requirement「Followup completion is bound to the running followup」：短命 followup 啟動時發執行 token（存在記憶體或 followup 列的執行欄位，依現有 claim 設計），`followup_complete` 驗證 token 與目前執行的 followup；結案摘要以不可信區塊送進常駐大腦並經共用 sanitize。驗證：A 的 session 結案 B 被拒且 B 仍 active；含結束標籤的摘要在大腦 prompt 中不出現該標籤；既有 `Test_Followup_*` 維持綠。
- [x] 1.3 落實 Requirement「Short-lived agents get a minimal tool set」：區分常駐大腦與短命 session 的工具清單，短命 session 只開放 `send_message`、`followup_complete`（限 followup 回合）與唯讀工具。驗證：短命 session 的工具清單不含 `heartbeat_*`、`followup_add`、`followup_cancel`、排程寫入類工具，直接呼叫被拒；常駐大腦工具清單不變；第十批契約維持綠。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2, 1.3] `make test`、`make linter`、`make wire` 通過；`git archive HEAD` 匯出後以 go.work 建置成功（只有跑契約測試時設 `GOWORK=off`）；契約測試第一到十一批中 Go 已實作的部分以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。
