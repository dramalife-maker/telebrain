## Why

擁有者 2026-12-19 盤點了 telebrain 裡由大模型做、其實是是非題的判斷點（參考 Freefall 的快速決策做法），選了先改這一處：worker 每推一次 `progress`，PM 就開一個回合。PM 是常駐 session，對話要到 24 小時或 150,000 token 才換新，每個回合都重讀整段對話，而多數進度不需要 PM 做任何事。

## What Changes

- worker 的 `progress` 事件照樣存進事件表、照樣改 worker 的狀態、照樣在畫面上看得到，但不再單獨給 PM 一個回合。
- 這些進度在 PM 佇列裡等著，下一個要 PM 處理的項目（擁有者的話、`blocked`、`done`、`failed`、問題、提醒等）來時，依先後放在那個項目前面，同一個回合一起送出。
- 只有進度在等時，不開 PM、不給 PM 回合。
- worker 呼叫 `studio_event` 推 `progress` 時，工具回覆改成說 PM 下一次有事要處理時會一起看到。
- 等待中的進度只留在記憶體：不存進 `studio_pm_queue`、不算進控制台的「PM 開不起來，N 則訊息排著」（`pm_waiting`）。重啟後這些進度不再送給 PM（進度仍在事件表，重啟本來就會打斷 worker）；`blocked` 等其他項目照舊存進資料庫，重啟後送給 PM。不加欄位、不加 migration。
- PM 回合中途失敗或被重開而把項目放回佇列時，併進那個項目的進度文字跟著項目留下。

## Non-Goals

- 用小模型判斷哪些進度值得叫醒 PM（之後可以接共用的快速判斷介面）。
- 子 worker 的事件：仍照舊推給開它的 worker。
- `blocked`、`done`、`failed` 與其他通知：照舊叫醒 PM。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `studios`：worker 的 `progress` 事件不叫醒 PM，跟下一個要 PM 處理的項目一起送出。

## Impact

- `services/studio/pm.go`（佇列項目的 passive 標記與 `takeNext` 合併；`persist` 跳過 passive 項目）、`services/studio/worker.go`（`progress` 以 passive 排入）。
- 測試：`services/studio/tasks_test.go`。
- 文件：`docs/subsystems/studios.md`。
