## 1. 實作

- [x] 1.1 落實 Requirement「Brain-created schedules respect the allow-list」：`schedule_add` 經過的 create command 套用 `go-schedule-chat-guard` 的共用 guard。驗證：MCP 工具測試涵蓋未允許的聊天被拒且未寫入、主場聊天成功；契約測試第五批 `Test_Schedule_*` 維持全綠（若有測試以未允許聊天建立排程，回報給 pm1，不改 `contract-tests/`）。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試已搬移部分以 Go 執行檔連跑兩次全綠且 `contract-tests/` 無修改。
