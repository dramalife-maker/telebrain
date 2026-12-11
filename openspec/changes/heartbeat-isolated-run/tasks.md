## 1. 實作

- [x] 1.1 落實「Heartbeat runs in its own short-lived session」與修改後的「Heartbeat fires on a configured interval and targets the main conversation」（design「執行方式」「送出」）。驗證：情境「Main session is untouched」「Busy main conversation does not stop the heartbeat」「Enabled heartbeat targets the home destination」。
- [x] 1.2 [after: 1.1] 落實「Delivered heartbeat reminders are noted to the main conversation」（design「背景提醒紀錄」）。驗證：情境「Next user message carries the reminder」，加上限 5 則、截斷 1,000 字。
- [x] 1.3 [after: 1.1] 落實「Heartbeat runs do not overlap」（design「不重疊」）。驗證：情境「Slow run skips the next tick」。

## 2. 整體驗證

- [x] 2.1 [after: 1.2, 1.3] 契約測試（`GOWORK=off`）全綠（心跳相關照新行為更新）；`make build`、`make test`、`make linter` 通過；`CHANGELOG.md` Changed 一句白話（心跳改用獨立的小 session 檢查，不再每次重讀整段主對話，省下大量用量）。

## 3. 擁有者驗收

- [ ] 3.1 [after: 2.1] 上線後觀察數天，pm1 以 ai-run-log 比較 kind=heartbeat 每次的快取讀取量與改前；擁有者確認心跳提醒照常、回覆提醒時協調者知道在說什麼。