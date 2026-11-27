## 1. 後端

- [x] 1.1 落實 Requirement「Confirmed inbox items are always written to mytodo」的設定與資料庫部分：`domain/settings`（config、secrets、validate、已知欄位清單、`testdata/first_run_config.json`）、`database/models`、`database/repository/settings.go`、`application/common/query/get_settings.go` 移除五個目的地欄位與 token 遮罩；新增版本化 migration，比照 remove-scheduler-timezone 已審過的做法，以 `dropColumnIfExists` 逐一刪除 `inbox_todo_destination`、`inbox_todo_mcp_name`、`inbox_todo_mcp_url`、`inbox_todo_mcp_token`、`inbox_todo_instruction`，DependsOn 最新版本，`schema.sql` 同步刪除；先確認這些欄位沒有 CHECK、索引、觸發器、檢視引用。停止讀寫這些欄位的程式必須和 migration 同一批。驗證：migration 測試（暫存資料庫）涵蓋「舊庫有欄位且其他設定非預設 → 欄位消失、其他值不變、`foreign_key_check` 乾淨」「重跑 no-op」「新庫沒有這些欄位」；設定解碼測試涵蓋「含 `inbox.todo_destination` 被拒」。
- [x] 1.2 落實同一 Requirement 的寫入路徑：`services/inbox/sink.go` 一律用 mytodo；刪除 `services/inbox/mcpsink.go`、`McpAgentSink`、`destinationGate`、`inbox.TodoInstruction` 等只服務 `mcp_agent` 的程式與測試；Wire 重生。落實 ADDED「mytodo sink is idempotent」：既有冪等測試保留並通過。驗證：`grep -rn "mcp_agent\|McpAgentSink\|destinationGate\|todo_mcp" --include=*.go` 只剩 migration 本身。

## 2. 前端

- [x] 2.1 `views/index.html` 移除「收件匣待辦目的地」區塊；`views/js/settings/form.js`、`readfirst.js` 移除對應欄位讀寫與摘要；`scripts/test-views.cjs` 同步。驗證：test-views 通過；設定頁存檔送出的 JSON 不含目的地欄位。

## 3. 契約測試與文件

- [x] 3.1 `contract-tests/` 移除 `Test_Inbox_TodoDestination_McpAgent` 與只為它存在的假 MCP 設定，harness 不再寫目的地欄位，保留 `Test_Inbox_TodoDestination_MytodoMarker`；README、AGENTS.md、`docs/design/go-inbox-db.md`、`contract-tests/README.md` 移除目的地說明，改寫成「一律本地，外部同步用連結器」。

## 4. 整體驗證

- [x] 4.1 [after: 1.1, 1.2, 2.1, 3.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）；以真實資料庫的本機暫存副本跑一次 migration 確認欄位移除、其他設定不變，用完刪除副本。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 重啟後，設定頁沒有「收件匣待辦目的地」區塊；從 Telegram 或控制台把一則收件匣項目加入待辦，待辦出現在本地待辦清單。
