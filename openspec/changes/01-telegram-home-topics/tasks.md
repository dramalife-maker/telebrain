## 1. 資料與 Telegram 介面

- [x] 1.1 migration 建表 `home_topics`（欄位、狀態、`(chat_id, kind)` 只能有一筆 `active` 的部分唯一索引，見 design「資料」），先派 dev:dba 審；repository 讀目前的主題、記新主題、退掉舊主題、記被拒的建立、讀最近一次建立失敗的時間。驗證：`cmd/rdbms/migrate` 測試（暫存資料庫跑兩次、第二筆 `active` 被擋）與 `database/repository` 測試。
- [x] 1.2 `services/telegram` 加 `createForumTopic`、分辨主題錯誤的函式（design「什麼算主題錯誤」列的四種）、不響的訊息、找不到原訊息仍送出的回覆。驗證：`services/telegram` 測試對假伺服器檢查請求欄位；連不上、429、5xx、其他 400 都不算主題錯誤。
- [x] 1.3 契約測試的假 bot 可以設定：有沒有主題模式、哪個主題寫不進去、建立被拒的錯誤；既有測試預設不建主場主題。驗證：`contract-tests/harness` 的測試，以及既有契約測試不改斷言全部通過。

## 2. 主題與退路

- [x] 2.1 [after: 1.1, 1.2] 元件 `HomeTopics`：啟動時依序補齊、開場白送得進去才算建好、失敗就停這一輪、最多等 30 秒、`chat.home_thread_id` 當作「跟協調者聊天」；沒有主題模式或主場是群組時什麼都不做。落實「Five home topics in the owner's private chat」。驗證：該元件的測試涵蓋規格的六個情境。
- [x] 2.2 [after: 2.1] 送出時換主題：主題錯誤就退掉、補建、送過去；6 小時內不重試，重啟後也算；補不起來改送主聊天並加第一行，按鈕、檔案、`rich_message` 各照 design「退路」處理。落實「A topic that cannot be written is replaced」與「Messages fall back to the main chat」。驗證：可調時鐘的測試涵蓋兩個需求的六個情境，並檢查同一則訊息不會送兩次。

## 3. 收訊與對話

- [x] 3.1 [after: 2.1] 在五個主題（含換掉的舊編號）與主聊天打的字都進主場那段對話，回覆回到打字的主題；白名單限制話題時也收；擁有者自己開的話題照舊。落實「Writing in any home topic is the main conversation」與修改後的「Main-chat classification follows operator home for group_id」「Each chat/thread maps to exactly one session」「New topics are opened only through a slash command, scoped to the invoking chat」。驗證：`services/brain`、`services/conversation` 測試：兩個主題各一則同一個 session、同時兩則依序回答、升級前的 session 接續、同一回合先送工作室回報再回擁有者時各到各的主題。
- [x] 3.2 [after: 3.1] 主場主題的訊息有 `H-` 編號、前綴帶 `topic=`；指令作用在主場；`/close` 在五個主題都拒絕；主場話題選單不列這些主題。落實修改後的「Owner messages in the main conversation get ids」「The brain sees the id of an owner message」「Operator home thread cannot be closed via /close」「Home topic list API」。驗證：`services/brain/home_messages_test.go`、`services/conversation` 的指令測試、`controllers/hometopics` 測試。

## 4. 每種訊息的去處

- [x] 4.1 [after: 2.2, 3.1] 對話服務這邊：開機問候與收件匣登入失效到「跟協調者聊天」，工作室通知到「工作室回報」，心跳與每日簡報到「待辦與提醒」，排程輸出到「待辦與提醒」，followup 結果到「跟協調者聊天」。落實「Messages go to the topic of their kind」的這幾列與修改後的「Startup hello is delivered to the operator home key」「Schedules to the home group fall back to the home thread」。驗證：`services/supervisor`、`services/brain`、`services/scheduler` 測試檢查每種訊息的主題，指定其他聊天或話題的排程不變。
- [x] 4.2 [after: 2.2] 收件匣與同事這邊：確認清單、追蹤提醒與催促草稿到「待辦與提醒」，建議、後續更新、控制台發起的討論、自動詢問、習慣、同事轉問到「收件匣」，整理失敗到「跟協調者聊天」；建議存的主場不變，分流前送的建議不過期。落實「Messages go to the topic of their kind」的其餘各列。驗證：`services/inbox`、`services/coworker`、`application/inbox` 測試；另加一個檢查：正式程式碼裡送到主場的呼叫都標了種類，沒標的只有「跟協調者聊天」。
- [x] 4.3 [after: 4.2] 群組摘要訊息：整理寫進資料庫之後，把這次寫出的內容摘要不響地送到「群組摘要」；太長從兩個群組之間切開；沒有內容或主題沒開就不送。落實「Group summaries are sent after a digest」。驗證：`services/inbox` 的整理測試涵蓋三個情境與超過 4096 字的切法。

## 5. 整體驗證與文件

- [x] 5.1 [after: 1.3, 3.2, 4.1, 4.3] 契約測試：第一次啟動建五個主題 → 重啟不再建 → 在「工作室回報」打字得到同一段對話的回答 → 刪掉一個主題後補建 → 建立被拒時改送主聊天而且只送一次。
- [x] 5.2 [after: 5.1] `docs/subsystems/telegram.md`、`brain.md`、`inbox.md`、`README.md`（BotFather 要先打開私聊主題、怎麼關）、`CHANGELOG.md` 的 `[Unreleased]` 白話說明。驗證：`go test .`。
- [ ] 5.3 [after: 5.2] `make test`、`make linter`、`make linter-new`、`make wire` 通過；契約測試在擁有者的 Windows 通過。
- [ ] 5.4 [after: 5.3] 擁有者部署後在自己的私聊試：先跑 `scripts/spike_private_chat_topics.ps1`；看到五個主題；在「工作室回報」打字得到回答；手動刪掉「收件匣」後，下一則收件匣訊息補建它；不帶主題的訊息在主聊天看得到。
