## Why

PR #37 把工作室任務的狀態寫成表，逐格對照程式時找到 4 個原本就有的問題，擁有者 2026-12-24 決定全部修：

1. worker 已做完、只差 PM 回報時重啟，任務被標成失敗而且不能接續；PM 之後補的回報收下了，任務還是失敗。
2. 失敗、停止或被重啟中斷的任務，PM 交回報照樣收。
3. 被中斷的任務先收了回報，擁有者再按接續，舊回報的紀錄沒清；新 worker 做完時回報被拒，任務一直停在進行中，沒有提醒。
4. 接續後在等擁有者回答、沒有 worker 的任務，PM 可以直接交回報，讓它變成「可以標完成」。

另外規格「Restart ends running studio sessions」說等擁有者的任務重啟後都算失敗，但接續後等回答、沒有 worker 的任務其實不受影響。

## What Changes

- 重啟只把 worker 被它打斷的任務標失敗。worker 已結束、還沒交回報的任務維持「等 PM 回報」；PM 重開後再收到一次那件任務的 done 事件（重啟前排給 PM 的 done 事件或提醒還在待辦裡的話就用那一則，不重複），之後照平常流程：沒交回報提醒一次，提醒後還沒交就失敗「沒有交回報」。
- `studio_report` 只收 worker 已結束、在等回報的任務。等擁有者回答的任務（包括接續後沒有 worker 的）回「在等擁有者回答」；失敗、停止、被重啟中斷的任務回「已經結束」。都不存回報。
- 接續被中斷的任務時清掉 `result_event_id`，新 worker 做完後的回報照常收下。
- 規格「Restart ends running studio sessions」改寫成上面的行為。
- 狀態表：「等 PM 回報 × 程式重啟」改成留在「等 PM 回報」；`repositoryTakes` 拿掉 repository 現在會拒絕的回報組合。

## Non-Goals

- 改變失敗、停止任務的其他行為，或讓失敗的任務可以接續。
- 資料庫 migration：不需要。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `studios`：重啟留下等回報的任務；回報只收等回報的任務；接續清掉舊回報。
