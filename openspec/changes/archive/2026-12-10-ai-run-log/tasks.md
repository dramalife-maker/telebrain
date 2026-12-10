## 1. 實作

- [x] 1.1 落實「Every AI turn writes one usage log line」：種類代碼常數、`IsolatedTurn.Kind`、既有 session 回合與排程／followup 執行的記錄、各呼叫點指定種類（design「日誌格式」「工作種類代碼」「寫在哪」）。驗證：情境「Background advice analysis is logged」「Failed turn is logged」「Turn on an existing session is logged」「No content in the line」的單元測試；design 列的呼叫點 kind 測試。
- [x] 1.2 [after: 1.1] 查 ACP 與 Codex backend 是否回報 token 用量；有就寫進日誌欄位，沒有就在回報中說明。驗證：有用量時含 token 欄位、沒有時不含的單元測試。

## 2. 整體驗證

- [x] 2.1 [after: 1.2] 契約測試（`GOWORK=off`）全綠；`make build`、`make test`、`make linter` 通過；`CHANGELOG.md` Added 一句白話（日誌會記每次 AI 執行的種類、模型與耗時，方便估算用量）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 上線一天後，pm1 從日誌統計各 kind／model 的次數與耗時交給擁有者。 2026-12-10 擁有者指示封存。統計仍於上線滿一天後交付。