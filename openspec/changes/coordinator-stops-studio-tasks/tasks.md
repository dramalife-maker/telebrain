## 1. 狀態與資料

- [ ] 1.1 停掉的任務可以接續：狀態表加 `stopped --接續--> queued` 與 `stopped --接續--> waiting_no_worker`；`resumable` 收 `stopped`；`NotResumableError` 的說明改成「被程式重啟打斷或被停止的任務可以接續」；`openQuestion` 還原停止前沒回答的問題。標註 `studios / Only interrupted tasks resume` 的既有測試逐一對照新規則，情境改名後標註也要改；其中 `services/studio/resume_test.go` 的 `Test_ResumeTask_RefusesATaskARestartDidNotInterrupt` 與 `Test_ResumeTask_RefusesAResumedTaskStoppedInTheQueue` 斷言停掉的任務不能接續，要改成可以；失敗（非重啟）與已完成的照舊拒絕。落實修改後的「Resuming a task a restart interrupted」與「Resuming a stopped task」的資料部分。驗證：`database/repository/studio_lifecycle_test.go`、`studio_task_test.go`；以 `UPDATE_STATECHART=1 go test ./domain/studio -run Test_TaskStatechart_MatchesTheTable` 重產 `docs/subsystems/studio-task-states.md` 後，不帶變數再跑一次通過。
- [ ] 1.2 [after: 1.1] 接續停掉的任務時，worker 的提示寫擁有者停過、現在要接著做，不寫程式重啟；接不回 agent session 的新 session 也一樣；停在等擁有者的任務先回「需要你」；沒開始過就停掉的拿一般的 worker 提示。落實「Resuming a stopped task」。驗證：`services/studio/resume_test.go` 三個案例（做到一半、等擁有者、還在排隊）檢查送給假 agent 的提示與任務狀態。

## 2. 停止

- [ ] 2.1 [after: 1.1] worker 已做完、等 PM 回報的任務停不掉：狀態表拿掉 `awaiting_report` 的停止；`Manager.StopTask` 在主 worker session 已被 `done` 結束時不改任務，回可辨認的錯誤；剛開始、session 還沒存下來的任務照樣停得掉；`POST /api/studio-tasks/{id}/stop` 對應 409 與白話訊息。落實修改後的「Owner stops a studio session」。驗證：`services/studio/control_test.go` 加「先 done 再停」「停止與 done 同時」（同一案例跑 `-race -count=20`）與「回報之後照常收下」；`controllers/studio/controller_test.go` 檢查 409。
- [ ] 2.2 [after: 2.1] PM 的停止通知帶進度：第幾步、共幾步、那一步的文字放在不可信區塊；沒列步驟與沒開始各有一句；叫 PM 記進筆記、不要自己另開。驗證：`domain/studio` 的通知測試，含步驟文字裡夾帶區塊結尾標記的案例。

## 3. 協調者

- [ ] 3.1 [after: 2.2] brain 分開記停止次數：`ClaimStop(cited)` 沒有擁有者回合、沒附這個回合的編號、超過 5 次各回自己的錯誤，跟轉交互不佔次數，沒停成可以還回一次，回合結束時歸零。驗證：`services/brain/home_messages_test.go`。
- [ ] 3.2 [after: 3.1] `Manager` 的協調者停止：先看任務能不能停，再扣次數；停成才在同一個交易寫原話抄本、協調者訊息與狀態；回答帶工作室、做到第幾步、接著開始的任務與「接續」，沒停成說明是哪一種。落實「Coordinator stops a studio task」。驗證：`services/studio/coordinator_test.go` 涵蓋規格的五個情境，加上同一則原話不重抄、交易失敗時工作室對話沒有多一則。
- [ ] 3.3 [after: 3.2] MCP 工具 `studio_stop`：註冊、說明文字（剛好一件直接停、好幾件先問、不能暫停或刪除）、加進 `CoordinatorStudioTools`、`ToolNames` 與 `withheldFromDiscussion`；`studio_send` 的說明拿掉「不能停止」。落實修改後的「Coordinator studio tools by session」。驗證：`services/mcp/studio_coordinator_test.go`（常駐拿得到；討論、排程、心跳、同事群組、工作室 session 拿不到）。

## 4. 控制台

- [ ] 4.1 [after: 2.1] 任務頁：排隊中也有「停止」，確認框依有沒有開始寫不同的話；停掉的任務顯示「接續」與「你停掉了這件任務，按『接續』讓 worker 接著做」；確認框提到停掉後可以接續；409 的訊息顯示在工作室的訊息列。驗證：`scripts/test-views.cjs` 的 studios 案例，1440 與 390 兩種寬度。

## 5. 整體驗證與文件

- [ ] 5.1 [after: 3.3] 契約測試（假 agent）：擁有者在主場說要停 → 協調者 `studio_tasks` → `studio_stop` → 任務已停止、排隊的下一件開始、PM 收到帶步驟的通知 → 呼叫接續 → worker 收到擁有者停過的提示。放在 `contract-tests/studio_coordinator_test.go`。
- [ ] 5.2 [after: 4.1, 5.1] `docs/subsystems/studios.md`、`mcp.md`、`brain.md` 寫新規則；`CHANGELOG.md` 的 `[Unreleased]` 用白話寫三件事：協調者能停任務、停掉的能接續、做完等回報的不會被停掉。驗證：`go test .`（含 CHANGELOG 用字檢查）。
- [ ] 5.3 [after: 5.2] `make test`、`make linter`、`make linter-new` 通過；`TZ=Asia/Taipei UI_TEST_FILTER=studios node scripts/test-views.cjs` 與契約測試在擁有者的 Windows 通過。
- [ ] 5.4 [after: 5.3] 擁有者實際試：在 Telegram 請協調者停一件在跑的、一件排隊的，再到任務頁把其中一件接續起來。
