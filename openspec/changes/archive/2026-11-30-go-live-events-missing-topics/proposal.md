## Why

擁有者回報：在收件匣跟大腦討論時，Telegram 已收到大腦回覆，控制台的討論窗卻不更新，要切到別的建議再切回來才看得到。控制台靠 `GET /api/events` 的事件刷新（`views/js/app.js` 監聽 `advice-thread`、`inbox`、`status`、`brain`、`logs`、`settings`），但 Go 版 `domain/event/event.go` 雖然定義了這六個 topic，程式裡沒有任何地方 `Publish` 它們，只有 todos、todo-sync、schedules、memory、projects、sessions 有送。事件串連線正常時前端不輪詢，所以這六類畫面都不會自動更新。

既有規格 `console-live-events` 的「Change detection for every writer」已規定每張表對應的 topic，以及每秒檢查 status／brain／logs；Go 版沒有做齊。

## What Changes

- 依 `console-live-events` 的對應表補齊發布：`inbox_candidates`、`inbox_advice_batches`、`inbox_advice_inputs` 的寫入發 `inbox`；`inbox_advice_messages`、`inbox_advice_batches` 的寫入發 `advice-thread`；`app_settings`、`agents`、`agent_models`、`chat_allowed`、`inbox_whitelist` 的寫入發 `settings`。不論寫入來自 API、大腦回合、MCP 工具或背景工作都要發。
- 有事件串連線時，每秒檢查執行狀態快照、`GET /api/brain` 回應、最新 log 檔的大小或修改時間，有變化就發 `status`、`brain`、`logs`。
- 補一個守門測試：`event.go` 的每個 topic 至少有一個正式程式碼的發布點。

## Impact

- 影響規格：`console-live-events`。
- 影響程式：`database/repository`（收件匣、建議、討論、設定）或其上層 command／service、`services/events`、`cmd/server` 的 provider 與 Wire。
- 不改資料庫結構、不改前端。
