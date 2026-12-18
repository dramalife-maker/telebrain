## Why

擁有者想把現在交給外部 AI、要每 10 分鐘輪詢才知道結果的工作，搬進 telebrain 自己的「工作室」：每個工作室有一個 AI 窗口，窗口把工作分給自己的 worker session，worker 做完主動推事件，協調者（大腦）只跟窗口說話、只收固定格式的短回報。完整設計見「telebrain 工作室系統設計」（2026-12-17 定稿）。

這個變更只做設計文件裡的「最小可驗證第一步」：證明「事件推送 + 窗口壓縮回報 + 硬停」這條骨幹能跑，其他都留到下一步。

擁有者的決定（2026-12-17 通話，逐題）：

1. 每個任務新開一段窗口對話；工作室本身與設定保留。
2. 插話一律經過窗口；停止鍵直接停掉 session，不經 AI。
3. 第一版窗口和 worker 都用 claude-code。2026-12-18 部署後改為：每個工作室選一個 AI Provider（第一版只列 kind 為 claude-code 的），不借用任何 agent；參考 Orca 的 bot（每個 bot 選 agent 種類、模型、固定一個資料夾、權限各自設定）。
4. 補充：窗口的模型與強度存在工作室設定；worker 的模型與強度寫在擁有者自己的工作室流程 skill，窗口派工時帶入，Go 檢查是否允許。
5. 對話紀錄原文存 7 天，摘要、事件與回報存 90 天（對話紀錄表在第二步）。
6. 「需要你決定」的回報只交給協調者，由協調者在主對話問；控制台亮徽章；不直接推 Telegram。
7. 工作室可以在自己的資料夾工作，也可以指定一個標為可寫的專案（指定專案在第二步）。
8. 上限：每個工作室 2 個 worker、全部 3 個 session、每日 token 先只提醒（第一步就照這些數字做；每日 token 提醒在第二步）。
9. 權限（2026-12-18）：窗口與 worker 跟現在的排程一樣：可讀整台電腦、可用讀網頁的工具；工作室指定的專案中有可寫的專案時可執行指令。交給工作室的內容由擁有者先過濾，並由擁有者與協調者確認後才指派。
10. 逾時（2026-12-18）：每個 worker 最多 60 分鐘，窗口最多 120 分鐘；穩定後可能拿掉。

## What Changes

- 新資料：`studios`（名稱、用途、窗口的 model 與 effort、狀態）、`studio_sessions`（角色 window／worker、狀態、任務標題、時間）、`studio_events`（種類與 ≤200 字摘要，保留 90 天）。回報在這一步存成 `report` 種類的事件。
- 工作室資料夾：每個工作室在 telebrain 資料目錄的 `studios\` 底下有自己的資料夾，窗口與 worker 都開在那裡；擁有者的工作室流程 skill 放在資料夾的 `.claude/skills/<名稱>/SKILL.md`。
- 指派：控制台「工作室」分頁可以新增工作室、指派一個任務。指派時 Go 新開一個 claude-code 窗口 session，開場只說「照工作室流程 skill 做」並附上任務。
- 三個 MCP 工具，每個 session 只拿到自己角色的工具（run token）：
  - 窗口：`studio_spawn(任務, model?, effort?)` 開 worker；`studio_report(結論, 摘要, 卡在哪, 需要你決定, 證據)` 交回報。
  - worker：`studio_event(種類, 摘要)` 推 progress、blocked、done。
- 事件推送：worker 回合開始與結束時 Go 自動寫 started、done／failed；worker 的事件摘要包成不可信區塊，排隊送進窗口當下一個回合。
- 回報：窗口的回報照字數限制驗證，存成事件，等這個窗口回合結束後才關閉窗口；用跟 followup 結果一樣的不可信區塊交給協調者；「需要你決定」為是時，協調者在主對話問擁有者，控制台的工作室列亮徽章。
- 窗口沒交回報：回合結束時沒交回報、也沒有 worker 在跑，Go 提醒一次；提醒後仍沒交就標失敗，並通知協調者。
- 停止：每張 session 卡片的「停止」只走 Go：取消回合、關閉 session、撤銷 run token、寫 stopped 事件；停 worker 時告訴窗口，停窗口時連它的 worker 一起停。
- 上限（Go 檢查，AI 改不動）：每個工作室最多 2 個 worker、全部工作室同時最多 3 個 session（含窗口）；worker 60 分鐘、窗口 120 分鐘逾時自動取消並寫 failed。
- 重啟：程式啟動時把沒結束的 session 標成 failed（事件 `interrupted`），被打斷的窗口通知協調者；沒送達的回報與通知重送。
- 權限：跟排程同一套無人值守閘門（決定 9）。telebrain 的 MCP 工具只給自己角色的那幾個，沒有 `send_message` 或其他會發訊息、改 telebrain 資料的工具；讀檔、讀網頁與（有可寫專案時）執行指令照排程的規則。
- 用量：`ai_runs` 多三種 RunKind：`studio_window`、`studio_worker`、`studio_result`（協調者讀回報的回合），並新增 `studio_id`、`studio_name` 兩欄記錄工作室（依賴 PR #19）。
- 控制台：頂端導覽在「用量」與「設定」之間多一個「工作室」分頁：工作室清單、每個 session 的狀態與最後事件、回報歷史、「停止」按鈕；狀態用 SSE topic `studios` 即時更新。

## Non-Goals

- 即時文字輸出、插話、暫停整個工作室、Telegram `/pause studios`。
- 協調者的 `studio_assign` 工具（第一步只從控制台指派）。
- 以可寫專案當窗口與 worker 的工作資料夾（決定 7，第二步；這一步只用指定的專案決定寫入與執行指令的權限）。
- 參考 Orca bot、留到之後：每個工作室各自的權限模式、排程與事件觸發、工作室自己的記憶檔、寫程式的 worker 各開一個 git worktree。
- `studio_reports` 獨立成表、`studio_threads`／`studio_messages` 對話紀錄表（決定 5，第二步）。
- 每日 token 提醒（決定 8，第二步）。
- claude-code 以外的 agent。
- Mini App 版本。
- 收件匣、偵測線、followup 的任何改變。

## Capabilities

### New Capabilities

- `studios`：工作室、窗口與 worker session、事件、回報、停止與上限。

### Modified Capabilities

- `control-console-shell`：修改「Top navigation bar」（多一個「工作室」分頁；以 PR #19 的版本為基礎）。

## Impact

- 前置：PR #19（`ai-usage-page`）已合併；本變更的導覽列需求和 RunKind 用量紀錄都建在它上面，導覽列需求保留了 #19 的兩個用量情境。封存時要先封存 `ai-usage-page`，再封存本變更。
- Affected specs: studios（新）、control-console-shell
- Affected code:
  - 領域：新套件 `domain/studio`（工作室、session、事件、回報欄位限制、上限規則）；`domain/agent/run.go`（`studio_window`、`studio_worker`、`studio_result`）；`domain/event/event.go`（topic `studios`）
  - 資料：migration 建 `studios`、`studio_sessions`、`studio_events`；`database/repository` 對應的 repository
  - 服務：新套件 `services/studio`（指派、開 session、事件佇列、逾時、停止、清理）；`services/mcp`（三個工具與兩種 run token）；`services/agenthome`（工作室資料夾）；回報交給大腦沿用 `domain/followup.ResultPrompt` 的不可信區塊做法
  - API：`controllers` 新的 `/api/studios` 路由
  - 畫面：`views/js/studios/`、`index.html` 的 `#view-studios`、`url.js`
  - 編號：`domain/entityref` 與 `views/js/shared/entity-ref.js` 加工作室 `W`
  - 文件：新檔 `docs/subsystems/studios.md` 與 `AGENTS.md` 表格一列；`CHANGELOG.md`
