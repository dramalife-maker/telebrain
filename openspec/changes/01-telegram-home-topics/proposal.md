## Why

telebrain 主動發給擁有者的 Telegram 訊息，除了指定聊天的排程，全部擠在同一個聊天：協調者的回覆、工作室回報、提醒、收件匣建議混在一起，要往上翻才找得到。擁有者 2026-12-26 決定按種類分到不同主題，看過原型後把第五類「收件匣」也獨立出來。

## What Changes

- 擁有者跟 bot 的私聊裡有五個主題：`跟協調者聊天`、`群組摘要`、`工作室回報`、`待辦與提醒`、`收件匣`。telebrain 啟動時建好並記住編號。
- 每種訊息固定送到一個主題，對照表寫在規格裡。
- 在任何一個主題打字，都是跟同一個協調者的同一段對話；回覆出現在你打字的那個主題。
- 你手動刪掉的主題，下次要送訊息時補建。
- 主題送不進去時，訊息改送主聊天，並在開頭寫明原本要送去哪裡，不會不見。
- 新增一種訊息：收件匣整理完，把群組摘要送到「群組摘要」主題，不響。現在摘要只存成檔案。
- bot 沒開私聊主題，或主場是群組時，全部照現在的方式送，不建主題。

## 我先定的做法

這幾點原型沒有逐項問過擁有者，審的時候可以改：

- 群組摘要送出時不響。
- Telegram 不讓建主題時，同一個主題 6 小時內不再試。
- 補建的主題是新的，舊主題裡的訊息不搬過去。
- 有設主場話題（`chat.home_thread_id`）時，那個話題就當作「跟協調者聊天」，不另外建。
- 沒有新增開關。要關掉就到 BotFather 關掉私聊主題，再重啟 telebrain。

## Non-Goals

- 群組主場的分流。
- 讓擁有者自己改主題名稱、數量或每種訊息的去處。
- 每個主題各自一段對話。
- 搬移舊訊息，或刪掉壞掉的主題。
- 工作室的決定改到 Mini App 回答（在 `02-studio-decisions-in-mini-app`）。
- 對話回覆以外的訊息改寫內容或格式。

## Capabilities

### New Capabilities

- `telegram-home-topics`：私聊主場的五個主題：建立、記住、補建、訊息分流、送不進去時的退路、在主題裡打字，以及群組摘要訊息。

### Modified Capabilities

- `configurable-home-thread`：開機問候的去處、主場的判定、`/close` 拒絕的範圍加上這五個主題。
- `home-message-ids`：在五個主題打的字也有 `H-` 編號，前綴帶主題名稱。
- `thread-scoped-sessions`：五個主題共用主場那段對話；系統可以在啟動時建立這五個主題。
- `home-thread-picker`：主場話題的選單不列 telebrain 自己建的主題。
- `schedule-management`：主場排程送到「待辦與提醒」。

## Impact

- Telegram 介面：`services/telegram`（建主題、判斷主題錯誤、不響的訊息、白名單、收訊）、`domain/chat`。
- 分流：`services/brain`、`services/conversation`、`services/supervisor`、`services/scheduler`、`services/inbox`、`services/coworker`、`application/inbox/command/advice_thread.go`。
- 資料：`database/repository`、`cmd/rdbms/migrate/files` 新的 migration（表 `home_topics`，需要 dev:dba 審）。
- API：`application/settings/query/list_home_topics.go`。
- 測試：上面各套件、`contract-tests/harness/fakebot.go` 與新的契約測試。
- 文件：`docs/subsystems/telegram.md`、`brain.md`、`inbox.md`、`README.md`、`CHANGELOG.md`。
- 外部限制：Telegram Bot API 9.4（2026-02-09）起 bot 能在私聊建主題，擁有者要先在 BotFather 打開。私聊主題 2026 年出過幾次問題，見 design。
