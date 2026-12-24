## 1. 程式

- [x] 1.1 `InterruptRunning` 只把有 session 被打斷的任務標失敗，回傳等回報的任務；`Manager.Start` 對待辦裡沒有 done 事件或提醒的等回報任務，再排一次 done 事件。驗證：`services/studio` 測試 `Test_Restart_KeepsATaskThatWaitsForItsReport`、`Test_Restart_GivesThePMTheDoneEventAgain`。
- [x] 1.2 `ReportTask` 只收 `running`、沒有結果的任務；`Manager.report` 對等擁有者回答、已結束的任務各回一句拒絕。驗證：`Test_Report_RefusesAnEndedTask`、`Test_Report_RefusesAResumedTaskThatWaitsForTheOwner`。
- [x] 1.3 `ResumeTask` 清 `result_event_id`。驗證：`Test_ResumeTask_ClearsTheOldReport`。
- [x] 1.4 狀態表、狀態圖、`repositoryTakes` 跟著改。驗證：`domain/studio`、`database/repository` 的狀態表測試。
- [x] 1.5 `docs/subsystems/studios.md`。

## 2. 擁有者

- [ ] 2.1 擁有者在自己的工作室實際試：worker 做完、PM 還沒交回報時重啟，任務仍在等回報，PM 交了回報後可以標完成。
