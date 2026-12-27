# 工作室任務狀態

<!-- 由 domain/studio/lifecycle_test.go 從 domain/studio/lifecycle.go 的 TaskTransitions 產生，不要手改。改了表就跑 UPDATE_STATECHART=1 go test ./domain/studio -run Test_TaskStatechart_MatchesTheTable -->

任務的狀態是存下來的 `status` 再依 worker session 有沒有結束、有沒有回報、擁有者有沒有標完成、是不是被重啟中斷細分（`studio.TaskStateOf`）。沒列在圖上的「狀態 × 事件」不會改變任務：寫入被拒或什麼都不變。`database/repository/studio_lifecycle_test.go` 從每個狀態對每個寫入跑一次，對照這張表。

```mermaid
stateDiagram-v2
    state "排隊中" as queued
    state "進行中（worker 在跑）" as running
    state "等擁有者回答" as needs_you
    state "等 PM 回報（worker 已結束）" as awaiting_report
    state "等擁有者回答（接續後，沒有 worker）" as waiting_no_worker
    state "可以標完成" as review
    state "已完成" as completed
    state "失敗" as failed
    state "被重啟中斷（可接續）" as interrupted
    state "已停止（可接續）" as stopped
    [*] --> queued : PM 開任務（studio_task_new）
    queued --> running : 開始（有空位、工作室沒暫停）
    queued --> stopped : 擁有者停止（任務頁，或請協調者停）
    running --> failed : worker 開不起來 / worker 失敗或逾時
    running --> needs_you : worker 問擁有者（studio_ask）
    running --> awaiting_report : worker 結束（done）
    running --> stopped : 擁有者停止（任務頁，或請協調者停）
    running --> interrupted : 程式重啟
    needs_you --> running : 擁有者回答（按鈕、任務頁、Mini App、PM 轉述擁有者在工作室說的話）
    needs_you --> failed : worker 失敗或逾時
    needs_you --> stopped : 擁有者停止（任務頁，或請協調者停）
    needs_you --> interrupted : 程式重啟
    awaiting_report --> review : PM 交回報（studio_report）
    awaiting_report --> failed : 提醒後仍沒交回報
    awaiting_report --> awaiting_report : 程式重啟（PM 再收到一次 done 事件）
    waiting_no_worker --> queued : 擁有者回答（按鈕、任務頁、Mini App、PM 轉述擁有者在工作室說的話）
    waiting_no_worker --> stopped : 擁有者停止（任務頁，或請協調者停）
    review --> completed : 擁有者標為完成
    review --> queued : 擁有者在任務頁要接著做
    interrupted --> queued : 擁有者按接續（中斷時沒有問題在等）
    interrupted --> waiting_no_worker : 擁有者按接續（中斷時有問題在等擁有者）
    stopped --> queued : 擁有者按接續（停止時沒有問題在等）
    stopped --> waiting_no_worker : 擁有者按接續（停止時有問題在等擁有者）
```

從任何狀態：擁有者刪除（先停掉 worker） → 已刪除。

| 從 | 事件 | 條件 | 到 | 程式 |
| --- | --- | --- | --- | --- |
| （還沒有任務） | PM 開任務（studio_task_new） |  | 排隊中 | `Repository.CreateTask ← Manager.taskNew` |
| 排隊中 | 開始 | 有空位、工作室沒暫停 | 進行中（worker 在跑） | `Repository.StartNext ← Manager.startQueued` |
| 排隊中 | 擁有者停止（任務頁，或請協調者停） |  | 已停止（可接續） | `Repository.StopTask ← Manager.stop（StopTask、StudioStop）` |
| 進行中（worker 在跑） | worker 開不起來 |  | 失敗 | `Repository.EndTask(failed) ← Manager.startQueued → failTask` |
| 進行中（worker 在跑） | worker 問擁有者（studio_ask） |  | 等擁有者回答 | `Repository.Ask ← Manager.ask` |
| 進行中（worker 在跑） | worker 結束（done） |  | 等 PM 回報（worker 已結束） | `Repository.EndSession(done) ← Manager.finishSession → conclude` |
| 進行中（worker 在跑） | worker 失敗或逾時 |  | 失敗 | `Repository.EndTask(failed) ← Manager.failSession（pumpWorker、CheckTimeouts）` |
| 進行中（worker 在跑） | 擁有者停止（任務頁，或請協調者停） |  | 已停止（可接續） | `Repository.StopTask ← Manager.stop（StopTask、StudioStop）` |
| 進行中（worker 在跑） | 程式重啟 |  | 被重啟中斷（可接續） | `Repository.InterruptRunning ← Manager.Recover` |
| 等擁有者回答 | 擁有者回答（按鈕、任務頁、Mini App、PM 轉述擁有者在工作室說的話） |  | 進行中（worker 在跑） | `Repository.Answer ← Manager.Answer、AnswerDecision、sendWorker → answerThenPush` |
| 等擁有者回答 | worker 失敗或逾時 |  | 失敗 | `Repository.EndTask(failed) ← Manager.failSession（pumpWorker、CheckTimeouts）` |
| 等擁有者回答 | 擁有者停止（任務頁，或請協調者停） |  | 已停止（可接續） | `Repository.StopTask ← Manager.stop（StopTask、StudioStop）` |
| 等擁有者回答 | 程式重啟 |  | 被重啟中斷（可接續） | `Repository.InterruptRunning ← Manager.Recover` |
| 等 PM 回報（worker 已結束） | PM 交回報（studio_report） |  | 可以標完成 | `Repository.ReportTask ← Manager.report` |
| 等 PM 回報（worker 已結束） | 提醒後仍沒交回報 |  | 失敗 | `Repository.EndTask(failed) ← Manager.afterPMTurn` |
| 等 PM 回報（worker 已結束） | 程式重啟 | PM 再收到一次 done 事件 | 等 PM 回報（worker 已結束） | `Repository.InterruptRunning ← Manager.Recover；Manager.Start → doneAgain` |
| 等擁有者回答（接續後，沒有 worker） | 擁有者回答（按鈕、任務頁、Mini App、PM 轉述擁有者在工作室說的話） |  | 排隊中 | `Repository.Answer ← Manager.Answer、AnswerDecision、sendWorker → answerResumed` |
| 等擁有者回答（接續後，沒有 worker） | 擁有者停止（任務頁，或請協調者停） |  | 已停止（可接續） | `Repository.StopTask ← Manager.stop（StopTask、StudioStop）` |
| 可以標完成 | 擁有者標為完成 |  | 已完成 | `Repository.CompleteTask ← Manager.CompleteTask` |
| 可以標完成 | 擁有者在任務頁要接著做 |  | 排隊中 | `Repository.ReopenTask ← Manager.OwnerToTask → reopen` |
| 被重啟中斷（可接續） | 擁有者按接續 | 中斷時沒有問題在等 | 排隊中 | `Repository.ResumeTask ← Manager.ResumeTask` |
| 被重啟中斷（可接續） | 擁有者按接續 | 中斷時有問題在等擁有者 | 等擁有者回答（接續後，沒有 worker） | `Repository.ResumeTask ← Manager.ResumeTask` |
| 已停止（可接續） | 擁有者按接續 | 停止時沒有問題在等 | 排隊中 | `Repository.ResumeTask ← Manager.ResumeTask` |
| 已停止（可接續） | 擁有者按接續 | 停止時有問題在等擁有者 | 等擁有者回答（接續後，沒有 worker） | `Repository.ResumeTask ← Manager.ResumeTask` |
| 任何狀態 | 擁有者刪除（先停掉 worker） |  | 已刪除 | `Repository.DeleteTask ← Manager.DeleteTask（stopSessions 先停）` |
