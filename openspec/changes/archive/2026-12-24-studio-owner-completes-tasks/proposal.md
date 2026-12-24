## Why

擁有者 2026-12-23 實際用工作室後發現：PM 交回報那一刻任務就自動變成「已完成」，擁有者還沒看過結果、也沒機會說「還沒好」。他要改成像 Claude Duet 一樣，由擁有者自己決定任務是不是完成了。

## What Changes

- PM 用 `studio_report` 交回報後，任務不再直接算完成，而是「可以標完成」：放在任務面板的 `需要你` 群組，算進工作室的 `需要你` 數字，列表與任務頁顯示回報結論當摘要。
- 任務頁對「可以標完成」的任務多一個 `標為完成` 按鈕（`POST /api/studio-tasks/{id}/complete`）。按了任務才是 `已完成`，同時把回報標成已讀，PM 在下一個回合得知（不另外叫醒 PM）。
- 擁有者在「可以標完成」的任務頁輸入框說話，等於「還沒好，接著做」：任務回到排隊，照一般的 2 件上限開始，接續原本 worker 的 agent session（接不上就開新的，附上步驟與最後紀錄），擁有者的話當它的下一個提示；PM 收到通知，worker 做完要再交一次回報，任務再回到「可以標完成」。
- 「可以標完成」的任務 worker 已結束，不佔工作室的 2 件名額；程式重啟不動它；90 天清理不刪還沒標完成的任務。
- 協調者的 `studio_list` 多一個「可以標完成」數量，`studio_tasks` 列出所有還沒標完成的任務（不受 3 天限制），狀態寫「可以標完成」。
- 失敗、停止照舊是結束狀態，不需要擁有者按完成。
- 資料庫：`studio_tasks` 加 `completed_at`（migration 1798600000，只加欄位；既有的已完成任務補上 `completed_at = ended_at`，不會跑進 `需要你`）。存的 `status` 仍是 `done`；API 與畫面把 `done` 且沒有 `completed_at` 的任務顯示成 `review`。

## Non-Goals

- 已標完成的任務重新打開。
- 失敗或停止的任務要擁有者確認。
- 協調者（主場）替擁有者標完成。
- 自動在幾天後標完成。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `studios`：任務在回報後等擁有者標完成；擁有者可在任務頁標完成或要 worker 接著做。

## Impact

- `domain/studio`（任務、提示、repository 介面）、`database/repository/studio_task.go`、`studio_handover.go`、`cmd/rdbms/migrate/files/1798600000_studio_task_completed_at.go`（需要 dev:dba 看）。
- `services/studio`（標完成、接著做、接續提示）、`application/studio`、`controllers/studio`、`routers/console.go`。
- `views/js/studios/studios.js`、`views/index.html`。
- 測試：repository、services/studio、controller、routes、`scripts/test-views.cjs`。
- 文件：`docs/subsystems/studios.md`、`CHANGELOG.md`。
