## 1. 資料與領域

- [x] 1.1 migration 1798600000：`studio_tasks.completed_at`，既有 `done` 補 `ended_at`。驗證：migration 測試。
- [x] 1.2 `studio.Task.CompletedAt`、`Reviewing()`、`Shown()`（`review`）；repository `CompleteTask`、`ReopenTask`；清理不刪等標完成的任務；`OpenTasks`、`TaskCounts`、`CoordinatorTasks` 算進 `review`。驗證：`database/repository` 測試。

## 2. 工作室流程

- [x] 2.1 `Manager.CompleteTask`：標完成、標已讀、被動通知 PM。驗證：`services/studio` 測試。
- [x] 2.2 任務頁對 `review` 任務說話：接著做（排隊、接續 agent session 或新 session 加擁有者的話、通知 PM、要再交回報）。驗證：`services/studio` 測試。
- [x] 2.3 PM 提示說回報後由擁有者標完成；協調者 `studio_list`／`studio_tasks` 顯示「可以標完成」。驗證：`domain/studio`、`services/studio` 測試。

## 3. API 與畫面

- [x] 3.1 `POST /api/studio-tasks/{id}/complete`；任務 JSON 的 `status` 用 `review`、加 `completed_at`。驗證：controller 與 routes 測試。
- [x] 3.2 控制台：`可以標完成` 狀態名稱與圖示、放進 `需要你`、任務頁 `標為完成` 按鈕、輸入框提示。驗證：`scripts/test-views.cjs` 的 studios 案例。
- [x] 3.3 `docs/subsystems/studios.md`、`CHANGELOG.md`。
- [ ] 3.4 在有 Chromium 的機器跑 `TZ=Asia/Taipei UI_TEST_FILTER=studios node scripts/test-views.cjs`。
- [ ] 3.5 dev:dba 看 migration 1798600000。
- [ ] 3.6 擁有者在自己的工作室實際試：標完成、接著做。
