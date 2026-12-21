## 0. 前置

- [x] 0.1 擁有者跑完 `studio-skeleton` 的 5.6；依序封存 `ai-usage-page`、`studio-skeleton`，確認 `openspec/specs/studios/spec.md` 存在且有本變更 MODIFIED／REMOVED 的每一條需求。
- [x] 0.2 擁有者決定任務頁直接跟 worker 說話的輸入框：留著（2026-12-18 14:38）。

## 1. 資料與領域

- [x] 1.1 [after: 0.1] `domain/studio`：任務、訊息、worker 紀錄、步驟、問題與選項的型別與長度限制；上限常數改成每工作室 2 件任務、拿掉總上限與 PM 逾時；名稱改為 PM（資料庫值不動）。驗證：表格測試。
- [x] 1.2 [after: 1.1] migration：建 `studio_tasks`、`studio_messages`、`studio_logs`，`studio_sessions` 加 `task_id`，重建 `studio_events`（新 `kind`、`task_id`）；先派 dev:dba 審。驗證：暫存資料庫升級、重跑兩次、舊事件搬過去筆數相同、CHECK 擋下不一致的狀態。
- [x] 1.3 [after: 1.2] `database/repository/studio.go` 對應的查詢；先數再開 worker 在同一個 immediate 交易。驗證：同時開兩件任務只有一件拿到第二個名額的測試。

## 2. PM、任務與 worker

- [x] 2.1 [after: 1.3] 落實「Owner talks to the studio PM」與「PM stays open and renews from notes」：常駐 PM、佇列、開場 prompt、換新。驗證：假 agent 的服務測試（第一則訊息開 PM、忙碌時排隊、24 小時與 token 門檻換新、忙碌時不換新）。
- [x] 2.2 [after: 2.1] 落實「PM opens tasks」「Tasks run one worker each」「Studio limits」：開任務、排隊、依序開始、`studio_task_send`、逾時扣掉等待時間。驗證：第三件排隊、依序開始、等待不計時、逾時連子 worker 一起停的測試。
- [x] 2.3 [after: 2.2] 落實「Worker events reach the PM by push」與「Workers open sub-workers」。驗證：子 worker 事件只送父 worker、父結束時子 worker 停止的測試。
- [x] 2.4 [after: 2.2] 落實「Worker asks the owner」：`studio_ask`、回答 API、對話訊息、通知 PM。驗證：已有問題時再問被拒、沒有問題時回答 409、回答後任務回到 running 的測試。
- [x] 2.8 [after: 2.7] 落實「Worker asks the PM a fact」與 `studio_task_send` 的擁有者原話：PM 的話不算擁有者的決定，附上問題之後的擁有者訊息才算回答（擁有者 2026-12-19 決定照 Claude Duet 的協調者）。驗證：PM 自己的話不清問題、附舊訊息不清問題、附別人的訊息被拒、附問題之後的訊息才清問題的測試。
- [x] 2.9 [after: 2.8] PR #21 審查修正：啟動中的 session 可停、PM 佇列不丟、子 worker 逾時、送話先確認 worker、資料庫批次與上限與複合外鍵、標題在區塊外淨化。驗證：見 PR 說明列的測試。
- [x] 2.10 [after: 2.9] PR #21 複審修正：PM 佇列存進資料庫（暫停中重啟也不丟）、PM 開不起來時佇列留著並稍後重試與標示、回答與送給 worker 一步完成、重試等待可打斷、新增工作室鈕無框。驗證：見 PR 說明列的測試。
- [x] 3.6 [after: 2.9] 落實「Pausing a studio」：API、服務、畫面。驗證：暫停時訊息不叫醒 PM、不開任務、重啟後仍暫停、繼續後依序處理的測試；controller 與路由測試；畫面測試。
- [x] 2.7 [after: 2.4] 落實「Owner talks to a worker from the task page」：任務頁訊息 API、送給 worker、通知 PM、需要你時算回答。驗證：排隊中與已結束回 409、worker 忙時排隊、PM 收到一則通知、問題清掉的測試。
- [x] 2.5 [after: 2.3] 落實「PM reports each task to the coordinator」與「Task that ends without a report」。驗證：worker 還在跑時回報被拒、回報後 PM 仍在、提醒一次後標失敗的測試。
- [x] 2.6 [after: 2.1] 落實「Studio tools by role」：三種 run token 與工具授權。驗證：`services/mcp` 測試（子 worker 呼叫 spawn、worker 呼叫 task_new、PM 呼叫 send_message、指到別的工作室的任務都被拒）。

## 3. 停止、刪除、重啟與清理

- [x] 3.1 [after: 2.3] 落實「Owner stops a studio session」（停任務、重開 PM）與「Deleting a task」。驗證：由深到淺停止、刪除後卡片顯示已刪除、刪除排隊中任務的測試。
- [x] 3.2 [after: 2.2] 落實「Renaming a task」。驗證：controller 測試。
- [x] 3.3 [after: 2.5] 落實「Restart ends running studio sessions」。驗證：重啟後進行中任務失敗、排隊中照順序開始、通知各一則、重跑兩次不重複寫的測試。
- [x] 3.4 [after: 1.2] 落實「Worker output is shown live and kept for 7 days」與「Studio data retention」。驗證：紀錄截斷、7 天與 90 天清理、刪除順序的測試。
- [x] 3.5 [after: 2.1] 落實「Studio turns are recorded as usage」：子 worker 記成 `studio_worker`，用量頁把 `studio_window` 顯示為 PM。驗證：`ai_runs` 寫入測試。

## 4. API 與控制台

- [x] 4.1 [after: 2.4, 2.7, 3.1] 工作室路由：對話、任務清單與詳情、任務頁訊息、改名、刪除、回答、停止、紀錄；拿掉 assign。驗證：`controllers` 測試與契約測試。
- [x] 4.2 [after: 4.1] 落實「Studio messages render limited Markdown」：`views/js/shared/markdown.js`。驗證：跳脫 HTML、只接受 http／https 連結、不支援的語法維持文字的測試。
- [x] 4.3 [after: 4.2] 落實「Studios tool in the control panel」與「Task panel width is remembered」：照 design「控制台」與原型重寫 `views/js/studios/`。驗證：`scripts/test-views.cjs`，含 390px、面板寬度記住、已完成預設折疊、選項按鈕在任務卡片下方、任務頁輸入框與停止鈕。

## 5. 驗證與文件

- [x] 5.1 [after: 4.1] 契約測試（假 agent）：擁有者送訊息 → PM 開兩件任務 → 第三件排隊 → worker 問問題 → 擁有者按按鈕 → worker done → PM 回報 → 協調者收到一則不可信區塊。
- [x] 5.2 [after: 4.3] `docs/subsystems/studios.md`（含 PM 與資料庫 `window` 的對照）、`CHANGELOG.md` `[Unreleased]` 白話說明。
- [x] 5.3 [after: 5.2] `make test`、`make linter`、`make wire`、`test-views` 全綠；Windows 上跑契約測試。
- [x] 5.4 [after: 5.3] 擁有者實際跑一次：在工作室跟 PM 交代兩件事、補充其中一件、回答一個問題，看畫面與回報。

## 7. 擁有者實測回饋（2026-12-19）

- [x] 7.1 落實「Studio sessions are told their folder and projects」：PM 開場、worker 與子 worker 第一個 prompt 列出工作室資料夾、每個專案的名稱、路徑、可寫或唯讀，以及這代表能做什麼；沒有專案時寫明。驗證：`domain/studio` prompt 測試（有可寫、有唯讀、沒有專案三種），`services/studio` 測試確認 PM 開場與 worker 第一個 prompt 真的帶上清單。
- [x] 7.2 [after: 7.1] PM 開著時擁有者改專案，排一則通知給 PM（新清單，進行中的 worker 照舊）。驗證：`services/studio` 測試：PATCH 專案後 PM 收到一則通知；PM 沒開時不排。
- [x] 7.3 [after: 7.2] `docs/subsystems/studios.md` 同步；`make test`、`make linter`；契約測試跑工作室那幾個。

## 8. 被重啟打斷的任務可以接續（擁有者 2026-12-20）

- [x] 8.1 實測（約 30 分鐘為限，在暫存目錄、假的工作室資料夾，不接正式資料）：claude-code 的 ACP `session/resume` 接回舊 session 時，新的 `mcpServers`（新的 run token）是否生效、舊的工具清單是否沿用。結果寫進 design；接回後拿不到工具就一律走「開新 session」的路。
- [x] 8.2 [after: 8.1] 落實「Resuming a task a restart interrupted」：`POST /api/studio-tasks/{id}/resume`、只接受被重啟打斷的任務、排隊與暫停規則、先接回舊 agent session 失敗再開新的、`started` 事件「接續」、通知 PM；不加 migration。驗證：`services/studio` 決定性測試（接回成功、接回失敗改開新、滿 2 件時排隊、暫停時不開、非 interrupted 回 409），`controllers/studio` 與路由同源測試。
- [x] 8.3 [after: 8.2] 任務頁對被重啟打斷的任務顯示「接續」鈕（圖示優先，`btn-icon-text`），按下後即時更新。驗證：`scripts/test-views.cjs`，含 390px。
- [x] 8.4 [after: 8.3] `docs/subsystems/studios.md` 同步；`make test`、`make linter`、`test-views`；契約測試加一個「重啟後接續」的情境。

- [x] 8.5 [after: 8.2] 落實「Resuming a task that was waiting for the owner」：接續時從任務最後一筆 `asked` 事件（之後沒有 `answered`）取回問題與選項，不靠被清空的任務欄位、不加 migration；接續後回到 `needs_you`、按鈕回來、不開 worker；擁有者回答後才開 worker（接回或開新），帶接續提示與答案。驗證：repository 測試（打斷後仍能從 `asked` 事件取回問題與選項）、`services/studio` 決定性測試（接續後不開 worker、回答後才開並帶答案）、test-views（接續後選項按鈕出現）。
- [x] 8.6 [after: 8.5] 接續「等擁有者回答」的任務（不開 worker）也在同一交易寫一筆不帶 session 的 `started` 事件，摘要「接續（等擁有者回答）」；PM 照樣收到一則接續通知。驗證：`database/repository` 測試（接續後 `TaskEvents` 最後一筆是它）、`services/studio` 測試（PM 通知）。

## 9. 工作室清單的狀態圓點（擁有者 2026-12-20）

- [x] 9.1 落實「Studio list shows what each studio is doing」後端：`domain/studio.StateOf` 不把 PM 算成工作中，暫停的工作室狀態是 `paused`，件數只算 worker 在跑的任務。驗證：`domain/studio` 表格測試（只有 PM 開著是 idle、worker 在跑是 working、worker blocked 是 stuck、暫停時是 paused）、`application/studio` 或 controller 測試。
- [x] 9.2 [after: 9.1] 清單圓點：閒置不顯示、工作中綠色慢速呼吸閃爍（`prefers-reduced-motion` 時不動）、卡住紅色不閃、已暫停黃色（`--warn`）不閃；收合時同樣規則。驗證：`scripts/test-views.cjs`（四種狀態的圓點是否存在、顏色、是否有動畫，以及 reduced motion 時沒有動畫），含 390px 與收合清單截圖。
- [x] 9.3 [after: 9.2] `docs/subsystems/studios.md` 同步；`make test`、`make linter`、`test-views`。
- [x] 9.4 [after: 9.3] 清單拿掉「卡住」狀態（擁有者 2026-12-20）：`StateOf` 把 blocked 的 worker 算成 `working`，清單沒有紅點與「卡住」文字；標題列的「PM 卡住了」不變。驗證：`domain/studio`、controller 測試與 `scripts/test-views.cjs`。
