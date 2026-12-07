## 1. 實作

- [x] 1.1 落實「Schedules to the home group fall back to the home thread」（design「Decisions」）：`ResolveThread`、排程與 followup 執行時改用解析後的話題（送訊息、session key、傳檔、錯誤訊息）、建立與編輯時 thread 0 存成 NULL。驗證：單元測試涵蓋「Home group schedule without topic goes to the home thread」「Explicit topic is kept」「No home thread configured keeps General」「Thread zero is stored as no thread」與 followup 同情境。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] 契約測試（`GOWORK=off`）全綠；`CHANGELOG.md` Fixed 一句白話（例：送到家用群組、沒指定話題的排程會送到主場話題）；`make build`、`make test`、`make linter` 通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者看到原本跑到 General 的排程改送到主場話題。（擁有者已驗收 2026-12-07）
