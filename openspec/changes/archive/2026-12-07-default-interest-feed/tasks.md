## 1. 實作

- [x] 1.1 落實「Default interest feed schedule」（design「預設排程內容」「只建立一次」）：`state.schedule_interest_feed_seeded` 設定、啟動完成與套用設定後的檢查、用既有建立排程命令建立。驗證：單元測試涵蓋「Created once after setup」「Deleted schedule is not recreated」「No destination yet」、建立失敗鍵維持 false；不實際跑網路搜尋。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] 契約測試（`GOWORK=off`）首次設定完成後排程列表出現「興趣動態」；`AGENTS.md` 排程段落記一句；`CHANGELOG.md` Added 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者升級後在排程頁看到「興趣動態」，隔天 08:30 收到一則動態；不要時可以暫停。（擁有者已驗收 2026-12-07）
