## 1. 實作

- [x] 1.1 落實 Requirement「Untrusted turns need a backend that asks before every tool」：backend 新增「支援每個工具都徵詢」的宣告（目前只有 claude-code 為真）；不可信回合在啟動前同時檢查這個宣告與 `EnforcesPermissionGate`，任一不成立就回 `ErrUngatedAgent`，不啟動行程，並照該作業原本的方式記錄失敗；把 `AskBeforeEveryTool` 原本的「warning 後照跑」路徑移除。`GET /settings/api/setup/agents` 的 inbox 支援旗標改用同一條規則判斷。驗證：單元測試涵蓋 cursor 與 agy 在分析、分類、討論都被拒且沒啟動行程，claude-code 照常，setup agents API 的旗標正確。
- [x] 1.2 精靈與 AI Provider 分頁的限制說明：cursor、agy 也標示「收件匣的主動建議、分類、討論不能用」。驗證：test-views 情境。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；`scripts/test-views.cjs` 通過；契約測試第一到十一批以 Go 執行檔跑一次全綠（`GOWORK=off`）。
