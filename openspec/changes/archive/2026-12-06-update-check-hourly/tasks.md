## 1. 實作

- [x] 1.1 `CheckInterval` 改為 1 小時，落實「Update check against GitHub stable releases」的修改（design「Decisions」）。驗證：`Test_CheckInterval_IsOneHour`（「Hourly check」）；`go test ./services/desktop/selfupdate/` 綠。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Changed 一句白話（自動檢查更新改為每小時一次）；`make build`、`make test`、`make linter` 通過。（pm2 驗收 2026-12-06）
