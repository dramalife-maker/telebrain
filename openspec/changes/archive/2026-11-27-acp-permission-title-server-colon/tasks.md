## 1. 修正

- [x] 1.1 落實 Requirement「Permission titles of current claude-agent-acp are recognized」：`services/mcp/server.go` 的 `PermissionTitles` 加入 `ServerName + ": " + tool`。順便確認新版 claude-agent-acp 0.112.0 權限請求的其他欄位（例如 rawInput、kind）有沒有其他格式變化會影響 `services/agent/acp` 的路徑判斷；有就一併回報。驗證：單元測試涵蓋「排程閘門允許 `telebrain: send_message`」「拒絕 `other: send_message`」「followup 與短命 agent 清單、建議討論回合的 `allowsTitle` 也允許新格式」。
- [x] 1.2 契約測試：假 agent 能以 `telebrain: <tool>` 格式送權限請求，並新增排程情境「新格式 title → 訊息送達」。驗證：修正前紅、修正後綠，Go 執行檔跑一次。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 重啟後，下一次 agent 排程（例如每日晨報）正常送達，log 不再出現 `unknown tool, refused`。
