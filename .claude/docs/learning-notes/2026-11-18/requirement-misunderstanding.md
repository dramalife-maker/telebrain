<tl;dr>
**何時要想起：** 批次迴圈會逐筆呼叫外部服務，而收工或套用設定只應等正在進行的那一次呼叫。

**不要做：**
- 只在輪與輪之間的等待（`wait_pace`）或整輪 `run_once` 回來之後才看 `stopped`
- 把「停止等待」理解成取消整批，或把已經在飛的外部呼叫中途 abort
- 收工旗標只掛在背景迴圈，手動觸發的 run 另走一條不檢查的路徑

**要做：**
- 每一筆 `sync_todo` 開始前檢查 `control.stopped()`，已設旗標就 `break`
- 已進入的那一次外部呼叫讓它跑完或逾時，不中途取消
- `break` 之後仍把已完成的 successes／failures／last_error 寫入 `todo_sync_runs`，未處理的留待下一輪
- 背景 `run_sync_loop` 與手動 `spawn_sync_run` 傳同一把 `SyncControl`

**意圖：** 收工與套用設定不能被整批外部逾時拖住，只等正在進行的那一次呼叫。

**自問：** 若外部服務卡住、每筆都要等 30 秒，我是在每一筆呼叫前看收工旗標，還是要等整輪都逾時？手動 `POST /api/todo-sync/run` 有沒有走同一個檢查點？
</tl;dr>

## 使用者為何希望這樣改（意圖）

收工與套用設定不能被整批外部逾時拖住；只等正在進行的那一次呼叫。

使用者（PM）原話：規格是「停止等待，讓進行中的那一次外部呼叫完成或逾時後退出」——也就是只等目前那一筆。已完成的計數照常寫入 `todo_sync_runs`，未處理的留待下一輪。手動觸發的 run 也一樣。

## 問題描述

telebrain 的待辦外部同步 todo-sync-engine。背景迴圈 `run_sync_loop` 與手動 `POST /api/todo-sync/run` 都走 `run_once`。收工與套用設定（`src/main.rs`）會 `request_stop` 然後 await 迴圈，不 abort 進行中的外部呼叫。客戶端逾時 30 秒。

第一版實作只在輪與輪之間的等待（`wait_pace`）以及整輪 `run_once` 回來之後檢查 `stopped`。`run_once` 裡對每筆待辦呼叫 `sync_todo` 時沒有再看旗標。外部服務卡住時，每筆都要等 30 秒逾時，100 筆約 50 分鐘。這段期間收工與套用設定都被卡住。

修改前測試 `sync_loop_stop_finishes_only_the_inflight_call` 失敗：假伺服器擔住第一筆時 `request_stop`，第二筆仍被呼叫。assertion `left == right` failed，收工後不應再呼叫後續待辦，left: 2，right: 1（第一筆與第二筆的 `create_task` 都出現）。

## 錯誤原因

把「停止等待」理解成只取消輪與輪之間的 sleep，以及整輪 `run_once` 結束後才看旗標。規格要的是只等目前那一筆外部呼叫完成或逾時，然後退出；還沒開始的後續待辦不該再發出。

`run_once` 對每筆 `sync_todo` 沒有在呼叫前檢查 `stopped`。收工旗標因此擋不住同一輪裡尚未開始的外部呼叫。背景迴圈與手動觸發都走這條 `run_once`，檢查點若只放在輪與輪之間，兩條路徑會一起被整批逾時拖住。

## 解決方法

`run_once(pool, control)` 在每筆 `sync_todo` 之前若 `control.stopped()` 就 `break`。已進入的那一次外部呼叫不取消，跑完或逾時後離開。`break` 之後仍把已完成的 successes／failures／last_error 寫入 `todo_sync_runs`。`spawn_sync_run` 與 `run_sync_loop` 傳同一把 `SyncControl`。

修完後只有第一筆被呼叫，第二筆無對照，successes=1，迴圈在第一筆結束後退出。

## 避免方法

「停止等待」不是只取消輪與輪之間的 sleep；批次循環每開始下一筆外部呼叫前都要看收工旗標。不要中斷已經在飛的那一次呼叫。手動觸發與背景迴圈必須共用同一個檢查點。

- 每一筆外部呼叫前檢查 `stopped`，已停止就不再發下一筆
- 已在飛的那一次讓它完成或等到客戶端逾時，不 abort
- 已完成的計數照常寫入 `todo_sync_runs`，未處理的留待下一輪
- `run_sync_loop` 與手動 `POST /api/todo-sync/run`（`spawn_sync_run`）傳同一把 `SyncControl`

## 相關檔案

- `src/todo_sync/engine.rs` — `run_once`、`spawn_sync_run`、`run_sync_loop`、測試 `sync_loop_stop_finishes_only_the_inflight_call`
- `src/main.rs` — `request_stop` 後 await 同步迴圈，不 abort
