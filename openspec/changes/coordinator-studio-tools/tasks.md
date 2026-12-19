## 0. 前置

- [ ] 0.1 依序封存 `ai-usage-page`、`studio-skeleton`、`studio-pm-layout`，確認 `openspec/specs/studios/spec.md` 有本變更 MODIFIED 的「PM opens tasks」與「PM reports each task to the coordinator」。
- [x] 0.2 擁有者決定 `studio_send` 一定要附擁有者原話：至少 1 則、24 小時內（2026-12-19 選「一定要附」）。

## 1. 主場訊息編號

- [x] 1.1 `domain/chat.IncomingMessage` 加 `Forwarded`，dispatcher 套轉寄前綴時設為 true；`domain/entityref` 加 `H`（主場訊息）。驗證：dispatcher 測試（轉寄、相簿、一般訊息）、entityref 表格測試。
- [x] 1.2 [after: 1.1] migration 建 `home_messages`（先派 dev:dba 審）；repository 寫入（同一則平台訊息不重複）、依編號讀、清理。驗證：暫存資料庫升級跑兩次、重複寫入回同一編號、7 天清理的測試。（dev:dba 審查見 PR #22 審查留言 2026-12-19）
- [x] 1.3 [after: 1.2] 落實「Owner messages in the main conversation get ids」與「The brain sees the id of an owner message」：`services/brain` 在主場存擁有者訊息、前綴加 `msg=H-<n>`、開場簡報一句。驗證：別人的訊息、轉寄、指令、話題沒有編號；前綴格式；契約測試的 `chat_id` 規則仍抓得到。

## 2. 工作室資料

- [x] 2.1 [after: 0.1] migration：重建 `studio_messages`（角色 `coordinator`、內文上限 4096、`home_message_id`、`said_at`、`UNIQUE (studio_id, home_message_id)`）、`studio_tasks.source_message_id`、`studio_events.kind` 加 `handover`（先派 dev:dba 審）。驗證：暫存資料庫升級跑兩次、舊訊息 `said_at` 等於 `created_at`、CHECK 擋下錯的角色。（dev:dba 審查見 PR #22 審查留言 2026-12-19；0.1 的封存還沒做）
- [x] 2.2 [after: 2.1] `domain/studio`：協調者訊息、擁有者訊息的來源與原始時間、任務來源、`handover` 事件；PM 開場 prompt 與轉交 prompt；通知帶 `W-<n>` 與任務編號。驗證：prompt 測試（協調者的話標成不是決定、原話在區塊外、標題在區塊外淨化）。

## 3. 服務

- [x] 3.1 [after: 1.3, 2.2] 落實「Coordinator hands work to a studio」：`services/studio` 的轉交（一個交易、沿用已抄過的原話、暫停與 PM 開不起來照樣排隊）。驗證：轉交進 PM 佇列、24 小時外與不存在的編號被拒、同一則原話不重抄、暫停中排隊的測試。
- [x] 3.2 [after: 3.1] 落實修改後的「PM opens tasks」：任務記下來源；回答 `needs_you` 用 `said_at` 比。驗證：問題之前在主場說的話轉交後不算回答、問題之後說的才算的測試。
- [x] 3.3 [after: 3.2] 落實「PM's handling of a handover goes back to the coordinator」與「Questions on handed-over tasks reach the coordinator」。驗證：回合結束寫一筆 `handover`、沒開任務也沒說話也寫、被重啟打斷不寫且重給時寫、協調者轉交的任務問問題才通知的測試。
- [x] 3.4 [after: 1.3] brain 記下主場目前回合是否由擁有者訊息開的（`OwnerTurn`）。驗證：擁有者回合為真，工作室通知、提醒、心跳的靜默回合為假。

## 4. MCP 工具

- [x] 4.1 [after: 3.1, 3.4] 落實「Coordinator studio tools by session」「Coordinator lists studios」「Coordinator reads studio tasks」與 `studio_send`：`services/mcp` 註冊三個工具、`withheldFromDiscussion` 加上它們、短期清單不加。驗證：常駐拿得到、討論與短期拿不到、靜默回合 `studio_send` 被拒、列表排序與 30 件上限、`task_id` 與 `studio_id` 不符被拒、任務內容在不可信區塊。
- [x] 4.2 [after: 2.2] 落實修改後的「PM reports each task to the coordinator」：回報、失敗、中斷通知帶編號。驗證：`NoticePrompt` 測試。

## 5. 控制台

- [ ] 5.1 [after: 4.1] 落實「Handover shows in the studio conversation」：協調者訊息、主場原話的小標與時間、任務頁的來源。驗證：`scripts/test-views.cjs`（1440 與 390）。

## 6. 驗證與文件

- [ ] 6.1 [after: 5.1] 契約測試（假 agent）：擁有者在主場說話 → 協調者 `studio_list` → `studio_send` → PM 開任務 → 協調者收到 `handover` 通知帶任務編號 → worker 問問題 → 協調者收到通知 → 擁有者在主場回答 → 轉交 → 問題清掉 → 回報帶編號。
- [x] 6.2 [after: 6.1] `docs/subsystems/studios.md`、`mcp.md`、`brain.md`、`CHANGELOG.md` `[Unreleased]` 白話說明。
- [ ] 6.3 [after: 6.2] `make test`、`make linter`、`make wire`、`test-views` 全綠；Windows 上跑契約測試。
- [ ] 6.4 [after: 6.3] 擁有者實際跑一次：在主場交代一件事給工作室、在主場回答 worker 的問題、看到回報。

## 7. 實作時補上的（2026-12-19）

- [x] 7.1 main 的 `services/studio/access_test.go` 用 Windows 路徑，在 Linux 上 CI 失敗（d0483ae 起）；改成依作業系統組路徑。驗證：`go test ./services/studio/` 在 Linux 通過。
- [ ] 7.2 1.2 與 2.1 的 migration 還沒派 dev:dba 審；5.1 的 test-views 與 6.1 的契約測試這裡跑不了（沒有瀏覽器、沒有 sqlite3），要在 Windows 跑。服務層的整段流程已由 `services/studio/coordinator_test.go` 驗證。

## 8. 審查後的修正（PR #22 審查留言，2026-12-19）

- [x] 8.1 協調者的話放進不可信區塊、方括號換全形。驗證：`Test_Handover_PromptKeepsForgedOwnerWordsInTheCoordinatorBlock`。
- [x] 8.2 主場原話晚於問題送到協調者才算回答。驗證：`Test_Coordinator_QuestionsOnHandedOverTasks`、`Test_StudioRepository_Handover`。
- [x] 8.3 擁有者回合綁定本回合 `H` 編號、每回合 2 次、`defer` 結束。驗證：`Test_Brain_ClaimHandover_IsBoundToTheOwnersTurn`。
- [x] 8.4 只有主場算主場（編號、開場一句、工作室通知）。驗證：`Test_Brain_OtherGroupIsNotTheHome`。
- [x] 8.5 長訊息加附件不超過抄本上限。驗證：`Test_Message_TextFitsACopy`、`Test_StudioRepository_Handover`。
- [x] 8.6 主場訊息保留 7 天、清理自己跑。驗證：`Test_RunHomePrune_PrunesOnItsOwn`、`Test_HomeMessageRepository_RecordReadAndPrune`。
- [x] 8.7 PM 處理轉交出錯時通知說出錯。驗證：`Test_Coordinator_FailedHandoverTurnIsReported`。
- [x] 8.8 `home_messages` 寫入改成一句 `INSERT … RETURNING`。驗證：`Test_HomeMessageRepository_RecordReadAndPrune`。
