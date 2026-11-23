## 1. 實作

- [x] 1.1 落實 Requirement「Datetime, project and send_file tool parity」：對照 Rust 版 `src/mcp/tools.rs` 的 `datetime_*`、`project_list`、`project_propose`、`send_file` 與 `openspec/specs/{datetime-tools,agent-reply-channel}`，實作工具並登記白名單；時間計算使用可注入時鐘與設定時區。驗證：工具單元測試（含固定「現在」的 datetime 測試）；四個對應契約測試對 Go 執行檔通過。
- [x] 1.2 落實 Requirement「Permission requests with unknown path fields are unsafe」與「Advice read gate checks the kind before the title」：修改 `services/agent/acp/ask.go` 與 `services/brain/advice.go`。驗證：未知路徑欄位的 read 請求被判為不安全；白名單標題但帶 command 或 paths 的請求不以標題放行；既有閘門測試維持綠。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 乾淨建置；契約測試第一到九批與第十批工具四項以 Go 執行檔連跑兩次全綠（心跳與追蹤屬 `go-heartbeat-followups`，除外），且 `contract-tests/` 無修改；交件前 `gofmt -l`、`go vet` 乾淨。
