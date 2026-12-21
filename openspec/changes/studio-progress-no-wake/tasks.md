## 1. 進度不叫醒 PM

- [x] 1.1 落實「Worker events reach the PM by push」的修改：`progress` 以 passive 項目排進 PM 佇列；`pumpPM` 只在有非 passive 項目時給 PM 回合，並把前面的 passive 項目依序併進那個回合；`handled` 刪掉合併進去的資料列。驗證：`Test_Tasks_ProgressWaitsForTheNextPMTurn`、`Test_Tasks_BlockedWorkerReachesThePM`。
- [x] 1.2 `docs/subsystems/studios.md` 記下新行為。
- [ ] 1.3 擁有者在自己的工作室實際跑一件會推多次進度的任務，確認 PM 在 done 時看得到進度、中途不被叫醒。
- [x] 1.4 等待中的 progress 只留在記憶體：`persist` 跳過 passive 項目、拿掉 `merged` 與 `handled` 的對應處理，不存進 `studio_pm_queue`、不算進 `pm_waiting`；PM 回合失敗放回佇列時進度文字跟著項目。驗證：`Test_Tasks_ProgressWithoutAPMIsNotStored`、`Test_Tasks_ProgressStaysWithAnItemThatIsPutBack`。
