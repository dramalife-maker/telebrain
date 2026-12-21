## Why

工作室交回報、PM 處理完轉交、worker 要擁有者決定時，協調者都會收到通知並回答，但通知回合走 `silentTurn`，回答（串流文字與 `send_message`）全部被丟掉，擁有者在主場收不到。控制台的工作室清單也只標「需要你」，任務完成沒有任何標示。

## What Changes

- 協調者在工作室通知回合說的話，以一則新訊息送到主場；沒說話就送一行固定文字。送出後才算送達；送失敗時保留文字下次重送，不重跑回合。轉交處理完只是開了任務時不通知擁有者；PM 有問題要問或處理出錯才說。
- 完成但還沒看的任務顯示藍色未讀圓點（清單、任務面板、對話裡的卡片），清單只放圓點、不寫件數文字；打開任務頁就消失。
- 用既有的 `studio_events.read_at`，不改資料表。

## Impact

- Affected specs: studios
- Affected code: `services/brain/studio.go`, `domain/studio`, `application/studio`, `database/repository/studio*.go`, `controllers/studio`, `views/js/studios/studios.js`, `views/css/pages.css`, `scripts/test-views.cjs`, `docs/subsystems/studios.md`
