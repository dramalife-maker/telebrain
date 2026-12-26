## Why

工作室的 worker 遇到要擁有者決定的事，現在的通知不完整：協調者轉交的任務，協調者會在主場把問題講一遍，擁有者打字回答，再由協調者與 PM 轉兩手；直接在工作室開的任務，問題只有控制台看得到，人不在電腦前就不知道。擁有者 2026-12-26 看過原型後決定：Telegram 只負責通知，決定到 Mini App 看完整內容再選。

## What Changes

- 不管任務是誰派的，worker 問了擁有者，Telegram 就有一則通知。同時好幾項合成一則。
- 通知只有一顆按鈕 `去 Mini App 處理`，沒有回答用的按鈕。只有一項時直接打開那一項，好幾項時打開清單。
- 前一則還沒處理又來一項：不響，更新同一則。處理掉幾項，通知也跟著變；都沒有了，按鈕收掉。
- Mini App 多一個分頁 `工作室`：待決定的清單，與每一項的完整內容、選項、自己寫答案的欄位。
- **BREAKING**：主場打字不再算回答工作室的問題，協調者也不再把問題轉述到主場。
- Mini App 沒開時，通知改成請擁有者到控制台處理。
- 提醒時段以外（半夜）照樣送通知，但不響。

## 擁有者後來定案的（2026-12-26 通話）

- 工作室的問題只能在 Mini App 或控制台回答，在主聊天打字不算。
- 半夜有決定照樣通知，改成靜音。「半夜」用現有的提醒時段設定（`heartbeat.active_hours`，預設 08:00–21:00）以外的時間。只管決定的通知，工作室回報照舊。

## 我先定的做法

這幾點原型沒有逐項問過擁有者，審的時候可以改：

- 通知最多列 5 項問題，再多寫「還有 n 項」。
- Mini App 的工作室分頁只有待決定的事，不放任務清單、停止、接續或標完成。
- 「可以標完成」不算決定，照舊用工作室回報通知。

## Non-Goals

- 在 Telegram 用按鈕或打字回答工作室的問題。
- 在 Mini App 看工作室對話、開任務、停止、接續、標完成。
- 收件匣建議、同事轉問改到 Mini App 回答。
- 改控制台任務頁現在的回答方式。

## Capabilities

### New Capabilities

- `studio-decisions`：等擁有者決定的事：清單與回答的 API、Telegram 上唯一一則通知、哪些地方不收答案。

### Modified Capabilities

- `studios`：工作室的問題不再送協調者；主場的話不能回答問題。
- `mini-app-ui`：工作室分頁與從通知按鈕直接打開的位置。
- `telegram-mini-app`：Mini App 的監聽多三條路由。

## Impact

- 要先有 `01-telegram-home-topics`：通知送到「工作室回報」主題，並共用它的退路。
- 領域與服務：`domain/studio`、`services/studio`、`services/brain/studio.go`、`services/telegram/inline.go`、`services/mcp/studio_coordinator.go`、`services/conversation/studio.go`。
- 資料：`database/repository/studio.go`、`database/repository/studio_task.go`、`cmd/rdbms/migrate/files` 新的 migration（表 `studio_decision_notice`，需要 dev:dba 審）。
- API：`application/studio`、`controllers/studio`、`routers/console.go`、`routers/miniapp.go`。
- 畫面：`views/mini` 新的工作室分頁、`views/mini/app.js`、`views/mini/index.html`、`views/mini/mini.css`。
- 測試：上面各套件、`contract-tests/studio_coordinator_test.go`、`contract-tests/miniapp_test.go`、`scripts/test-mini.cjs`。
- 文件：`docs/subsystems/studios.md`、`telegram.md`、`brain.md`、`docs/design/frontend.md`、`CHANGELOG.md`。
