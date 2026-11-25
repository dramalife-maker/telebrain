## 1. 修正

- [x] 1.1 落實 Requirement「Heartbeat is attached before startup is announced」：先讀 `.claude/docs/problems/go-heartbeat-tick-attach-race.md`，再調整 `services/conversation` 的啟動順序，讓 `startHeartbeat` 的 `Handle.Attach` 在送出問候之前完成；順序調不動時，改成讓 tick 等附掛完成。同時檢查其他在問候之後才附掛、會被 test tick 路由用到的元件（排程 executor、followup notifier、inbox advice/digest），一併處理。驗證：決定性測試以注入延遲附掛（例如測試用的 hook 或可注入的 attach 前等待）重現「問候後立刻 tick」：修正前必紅（`heartbeat_unavailable`），修正後必綠；把紅綠結果寫進問題紀錄的「實際」欄。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。
