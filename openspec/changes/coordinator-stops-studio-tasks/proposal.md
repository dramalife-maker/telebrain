## Why

擁有者 2026-12-26 說：協調者把事情交給工作室之後，沒有辦法幫他取消。現在要停一件任務，只能自己打開控制台的任務頁按「停止」。他看過可以點的原型後選定做法，這份規格照他選的寫。

## What Changes

- 協調者多一個工具 `studio_stop`：擁有者在主場說「那件停掉」，協調者停掉對應的任務，並附上擁有者的原話。
- 停之前不再問一次。只有對得上好幾件時，協調者才問是哪一件。
- 停止是立刻中斷，跟控制台現在的「停止」一樣，不留收尾時間。
- 停掉的任務可以按「接續」，回到排隊接著做。現在只有被程式重啟打斷的任務可以。
- 還在排隊的任務，任務頁也有「停止」。現在畫面上只能刪除，停止的 API 本來就收。
- worker 已經做完、PM 還沒交回報的那一小段，停止不生效，任務照常等回報。現在這時按停止會變成「已停止」，PM 的回報就收不進來。
- PM 收到的停止通知附上做到第幾步；由協調者停的，再附上擁有者的原話。

## 擁有者後來定案的（2026-12-26 通話）

- worker 已經做完、PM 還沒交回報的那一小段，按停止不生效。

## 我先定的做法

這幾點原型沒有逐項問過擁有者，審的時候可以改：

- 工具叫 `studio_stop`，不叫取消，因為畫面上一直叫「停止」。
- 擁有者的一個回合最多停 5 件，一次呼叫停一件。
- 協調者不能按「接續」，只有擁有者能在任務頁按。

## Non-Goals

- 協調者暫停工作室、刪除任務、接續任務，或把任務標為完成。
- 停止前先讓 worker 收尾（擁有者選了立刻停）。
- 自動復原或清掉停下來那一步做到一半的檔案。
- 在 Telegram 用按鈕停任務。
- 已標完成或「可以標完成」的任務改成已停止。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `studios`：協調者可以停任務；停掉的任務可以接續；等 PM 回報的任務不會被停掉；停止通知帶進度。

## Impact

- 任務狀態與提示：`domain/studio`（狀態表、停止通知、接續提示、可接續的判斷）、`docs/subsystems/studio-task-states.md`（由狀態表產生）。
- 流程與資料：`services/studio`、`services/brain/home_messages.go`、`database/repository/studio_task.go`、`database/repository/studio_handover.go`。不加 migration。
- 工具：`services/mcp/studio_coordinator.go`、`services/mcp/server.go`。
- API 與畫面：`controllers/studio/controller.go`、`views/js/studios/studios.js`。
- 測試：上面各套件的測試、`contract-tests/studio_coordinator_test.go`、`scripts/test-views.cjs`。
- 文件：`docs/subsystems/studios.md`、`docs/subsystems/mcp.md`、`docs/subsystems/brain.md`、`CHANGELOG.md`。
