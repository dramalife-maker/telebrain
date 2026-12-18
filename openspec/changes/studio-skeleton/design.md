## Context

- `domain/agent.Session` 有 `Prompt`、`Cancel`、`Close`；`OpenOptions` 有 `Cwd`、`OnEvent`、`Gate`、`Model`、`Effort`、`MCPServers`、`AskBeforeEveryTool`、`SystemPrompt`，每個 session 開的時候各自帶模型與強度。
- `services/mcp.RunRegistry` 發每次執行一把的 run token，結束就撤銷；工具依 token 的種類決定能不能用。
- 無人值守時的權限由 `services/scheduler` 的 unattended gate 與大腦的 `HomeGate` 管；codex 不受權限閘控制，cursor、agy 只有 ToolGate（docs/subsystems/agents.md）。
- followup 結果交給大腦時用 `domain/followup.ResultPrompt`，內容包在 `untrusted.Block` 裡。
- 控制台即時更新走 `services/events` 的 SSE，用 `domain/event.Topic` 分類。
- claude-code 的模型清單在模型目錄（`agent_models`，`application/modelcatalog.ListModels`，profile `claude-code`），不從 CLI 讀；`ModelLister.ReadModels` 不支援 claude-code。強度沒有固定清單，設定頁只用 `domain/settings` 的 `checkModelValues` 擋掉不安全的值。
- 編號前綴（`domain/entityref`）只看第一個字母，`S` 已是排程。
- 目前沒有全域的 AI 並發上限。
- PR #19（已合併）加了 `ai_runs`（每回合一筆、保留 90 天）與 RunKind 用途分類，排程帶編號與名稱；它的 change `ai-usage-page` 還沒封存。

## Goals / Non-Goals

Goals：一個工作室能從控制台收到任務，窗口開 worker、worker 推事件、窗口交一則短回報給協調者；擁有者在控制台看得到每個 session 的狀態，能硬停任何一個；上限由 Go 管。

Non-Goals：見 proposal。

## Decisions

### 資料

- `studios`：`id`（整數 AUTOINCREMENT，顯示為 `W-<n>`；`domain/entityref` 新增 `Studio` 字母 `W`、名稱「工作室」，前端表格同步）、`name`（1–40 字，`COLLATE NOCASE UNIQUE`，前後空白在 Go 去掉）、`purpose`（0–200 字）、`window_model`、`window_effort`（空字串＝全域設定）、`status`（`active`；`paused` 留給第二步）、`created_at`、`updated_at`。agent 第一版固定 `claude-code`，不存欄位。「閒置／工作中／卡住」由 session 推導，不存。
- `studio_sessions`：`id`、`studio_id`、`role`（`window`／`worker`）、`parent_id`（worker 指向它的窗口；`CHECK ((role='window') = (parent_id IS NULL))`）、`task`（標題：任務原文第一行去空白後的前 100 字）、`task_text`（任務原文，1–2000 字）、`model`、`effort`、`acp_session_id`（可空）、`status`（`idle`、`running`、`blocked`、`done`、`failed`、`stopped`）、`started_at`、`ended_at`、`last_event_at`（建立時等於 `started_at`）。`CHECK ((status IN ('done','failed','stopped')) = (ended_at IS NOT NULL))`。
- 「執行中」一律指 `ended_at IS NULL`（含 `idle`、`blocked`），上限與清單都用它。
- 每個工作室同時只有一個執行中窗口：`UNIQUE INDEX ON studio_sessions(studio_id) WHERE role='window' AND ended_at IS NULL`，第二筆 INSERT 失敗轉成 409。上限的「先數再寫」在同一個 immediate 交易裡做。
- `studio_events`：`id`、`studio_id`、`session_id`、`kind`（`assigned`、`started`、`progress`、`blocked`、`done`、`failed`、`interrupted`、`stopped`、`report`）、`summary`（≤200 字；`report` 存結論）、`report_json`（`CHECK ((kind='report') = (report_json IS NOT NULL))`、`json_valid`、長度 ≤4000）、`needs_decision`（0／1，只有 `report` 可為 1）、`read_at`（擁有者打開回報的時間，只有 `report` 有）、`notify`（0／1，要送給協調者的事件：`report`、「沒有交回報」與「被重啟打斷」的 `failed`／`interrupted`）、`delivered_at`（送達協調者的時間，只有 `notify=1` 有）、`created_at`。
- 外鍵：`studio_sessions.studio_id`、`studio_events.studio_id`、`studio_sessions.parent_id` 為 `ON DELETE RESTRICT`；`studio_events.session_id` 為 `ON DELETE CASCADE`。
- 索引：`studio_sessions(studio_id, role) WHERE ended_at IS NULL`；`studio_sessions(parent_id) WHERE parent_id IS NOT NULL`；`studio_events(session_id, id)`；`studio_events(created_at)`；`studio_events(studio_id, id DESC) WHERE kind='report'`；`studio_events(studio_id) WHERE kind='report' AND needs_decision=1 AND read_at IS NULL`；`studio_events(id) WHERE notify=1 AND delivered_at IS NULL`。部分索引的查詢條件要寫成相同的字面常數。
- 時間欄位都是 `+08:00` 文字並用 `instantFormat` 的 GLOB CHECK，照 `ai_runs`。
- `ai_runs` 新 migration（編號大於 1797800000）加 `studio_id INTEGER`、`studio_name TEXT`（可空、無外鍵、名稱快照、`CHECK (studio_name IS NULL OR studio_name <> '')`），先用 `pragma_table_info` 確認欄位不存在再 `ADD COLUMN`；`usage.Run`、`Record`、`Since` 同步。
- 清理：沿用 PR #19 用量清理的節奏，啟動 1 分鐘後與每 24 小時，在一個交易裡依序刪 90 天前的 `studio_events`、`ended_at` 早於 90 天的 worker、再刪同樣條件且已沒有 worker 指向的窗口（`NOT EXISTS`，留下的下一輪再刪）。工作室本身不清。
- 重啟：啟動後、開放指派前，在一個交易裡先為每個 `ended_at IS NULL` 的 session 寫一筆 `interrupted` 事件（摘要「程式重啟」；窗口的這筆 `notify=1`），再把它們標成 `failed` 並寫 `ended_at`。之後依 id 重送 `notify=1 AND delivered_at IS NULL` 的事件；通知文字帶事件 id，重複送達時協調者看得出是同一則。

### 工作室資料夾與 skill

- 資料夾：`<資料目錄>/studios/<n>/`（資料目錄是資料庫所在的資料夾，n 是編號的整數），建立工作室時建立；窗口與 worker 的 `Cwd` 都是它。
- skill：擁有者自己放在 `<資料夾>/.claude/skills/<名稱>/SKILL.md`。2026-12-18 實測（tasks 1.4）：用 claude-agent-acp 開 claude-code session，`Cwd` 設在暫存的 `<home>/studios/1/`，資料夾裡放 `.claude/skills/studio-flow-probe/SKILL.md`，請它不呼叫工具、列出可用的 skill，清單裡有 `studio-flow-probe`；`Cwd` 換成沒有 skill 的 `<home>/studios/2/` 就沒有（對照組）。所以專案 skill 會從 `Cwd` 載入，不需要在 `SystemPrompt` 指出位置。同一份清單也有擁有者使用者層級（`~/.claude`）與外掛的 skill，窗口開場 prompt 要寫明名稱才不會挑錯。
- 窗口開場 prompt 固定：說明它是工作室窗口、能用的工具與回報字數限制，接著是擁有者的任務原文。流程 skill 的名稱由 Go 列出 `<工作室資料夾>/.claude/skills/*/SKILL.md` 的資料夾名稱寫進 prompt（「照工作室流程 skill <名稱> 做」）；一個都沒有時改寫「沒有流程 skill，直接照任務做」。

### 指派與 session

- `POST /api/studios/{id}/assign`（任務 1–2000 字）：檢查上限，開窗口 session（`role=window`、`model`／`effort` 取工作室設定），寫 `assigned` 與 `started` 事件，送開場 prompt。每次指派都新開窗口；同一個工作室同時只能有一個執行中的窗口，有的話回 409。
- 窗口與 worker 用工作室的 AI Provider（見「AI Provider 與專案」），閘門跟排程相同（`scheduler.NewRunGate`，規則是 `NewHomeGate(工作室資料夾, 工作室的專案)`）：讀檔不限位置、可用讀網頁的工具、寫檔限工作室資料夾與工作室專案中可寫的專案、不能改 CLI 設定；工作室專案中有可寫的專案時可執行指令。`AskBeforeEveryTool` 照排程取 `domain.AsksBeforeEveryTool(resolved)`。telebrain MCP 工具只允許自己角色的那幾個，其他 telebrain 工具（含 `send_message`）列為保留標題一律拒絕。這是擁有者 2026-12-18 的決定：交給工作室的內容由擁有者先過濾、與協調者確認後才指派。
- 每回合用 `agent.WithRunKind`：窗口 `studio_window`，worker `studio_worker`，並帶工作室 id 與名稱（照 PR #19 帶排程編號與名稱的做法），用量頁就能分工作室看。

### MCP 工具與 run token

- `RunRegistry` 多兩種 run：`BeginStudioWindow(sessionID)` 與 `BeginStudioWorker(sessionID)`；token 在 session 結束或停止時撤銷。
- 窗口 token 只能用 `studio_spawn`、`studio_report`；worker token 只能用 `studio_event`。其他工具（含 `send_message`）一律拒絕。
- `studio_spawn(task, model?, effort?)`：`task` 1–2000 字；`model` 必須是模型目錄裡 claude-code 已啟用的模型，`effort` 必須通過設定頁同一個 `checkModelValues` 檢查，否則回錯誤；沒帶就用全域設定。上限不通過回錯誤並說明是哪一條。
- `studio_event(kind, summary)`：`kind` 只能是 `progress`、`blocked`、`done`；`summary` 1–200 字。
- `studio_report(conclusion, summary, blocker, needs_decision, evidence)`：結論 1 行 1–60 字、摘要 1–300 字、卡在哪 0–100 字、需要你決定 true／false、證據 0–5 個（每個 ≤200 字）。超過就回錯誤要它重寫，不截斷。

### 事件推送與窗口佇列

- worker 回合開始寫 `started`、結束時依結果寫 `done` 或 `failed`（Go 自動）。worker 呼叫 `studio_event` 寫 `progress`、`blocked`、`done`。
- 每筆 worker 事件放進它窗口的佇列；窗口一次只跑一個回合，空閒時取下一筆，包成 `untrusted.Block` 當 prompt 送進窗口（「worker <id> <種類>：<摘要>」）。
- 窗口呼叫 `studio_report` 時 Go 寫 `report` 事件、回傳成功給窗口；等這個回合結束（`Prompt` 回來）後，才關閉窗口 session、撤銷 token，還在跑的 worker 一起停（寫 `stopped`）。不能在工具呼叫裡直接關，否則會取消窗口自己正在跑的回合。
- 窗口回合結束時沒呼叫 `studio_report`、沒有執行中的 worker、佇列也是空的：Go 送一次提醒 prompt（「請現在呼叫 studio_report」）。提醒後的下一個回合結束時條件仍成立，就關閉窗口、狀態 `failed`、寫 `failed` 事件「沒有交回報」，並送一則通知給 home session 說這個工作室沒交回報就結束了。每個窗口 session 最多提醒一次。還有 worker 在跑或佇列有事件時不算空等，不提醒。

### 回報給協調者

- `report` 事件寫入後，Go 組一則跟 `ResultPrompt` 同樣格式的系統通知（「工作室 <名稱> 回報」＋不可信區塊，內容是結論、摘要、卡在哪、需要你決定、證據），沿用 followup 結果送進 home session 的方式（RunKind `studio_result`），成功後寫 `delivered_at`；送不出去的在下一次大腦空閒時重送。
- 通知文字要求協調者：需要你決定為是時，在主對話問擁有者；否則簡短轉述結論。
- 控制台的工作室列在有未讀且需要你決定的回報時亮徽章，擁有者打開那則回報後熄滅。

### 停止與逾時

- `POST /api/studio-sessions/{id}/stop`：`Session.Cancel`、`Close`、撤銷 run token、狀態 `stopped`、寫 `stopped` 事件。停 worker 時另放一筆「worker <id> 被擁有者停止」到窗口佇列；停窗口時先停它所有 worker。不經過任何 AI，AI 卡住也停得下來。
- 逾時：worker 開始後 60 分鐘、窗口開始後 120 分鐘還沒結束，Go 照停止的步驟處理，狀態 `failed`，事件摘要「逾時」；worker 逾時一樣通知窗口；窗口逾時時先停它的 worker，並通知協調者。

### 上限

- 全部工作室同時執行中的 session（含窗口）最多 3 個；每個工作室同時最多 2 個 worker；worker 最長 60 分鐘、窗口最長 120 分鐘。
- 指派與 `studio_spawn` 前檢查，超過就拒絕（API 回 409、工具回錯誤），不排隊。
- 數值寫成 `domain/studio` 的常數；第二步再看要不要改成設定。

### 控制台

- 頂端導覽在「用量」與「設定」之間加「工作室」（`view=studios`、`section=W-<n>`）。
- 左欄工作室清單：名稱、狀態（閒置／工作中／卡住）、執行中 session 數、需要你決定的徽章；「新增工作室」表單（名稱、用途、窗口模型、窗口強度）。
- 右側：「指派任務」按鈕與輸入框；窗口卡片在上、worker 卡片在下，各有狀態、任務、最後一筆事件、已跑多久、「停止」；下方是這個工作室的回報歷史。
- 即時更新：SSE topic `studios`，推 session 狀態與新事件（不推文字輸出）。

## Risks / Trade-offs

- claude-code 從 `Cwd` 載入 `.claude/skills` 已實測（見「工作室資料夾與 skill」）；之後 claude-code 升級若改變載入行為，要重測。
- 全部 3 個 session 的上限下，一個工作室開滿 2 個 worker 時，其他工作室不能再指派；超過就拒絕，不排隊。
- 回報送進 home session 會跟擁有者的對話搶同一個大腦回合；沿用 followup 結果的排隊方式。

### AI Provider 與專案（2026-12-18 部署後修正）

部署後發現程式把「claude-code」當成 agent 名稱（`services/conversation/studio.go` 的 `studioAgent`），正式環境沒有這個名稱的 agent，指派一定失敗。擁有者決定工作室直接選 AI Provider，不借用 agent，並可指定專案；參考 Orca 的 bot。

- `studios` 新 migration 加 `provider_id INTEGER`（可空；正式環境此表目前沒有列，可空是為了 ADD COLUMN），不設外鍵：Provider 被刪或改成別的 kind 時，指派回 409「這個工作室的 AI Provider 不存在或不是 claude-code，請重新選擇」，不開任何 session。新增與編輯一定要帶 kind 為 claude-code 的 Provider。
- `studio_projects(studio_id, project_id)`：照 `agent_projects` 的寫法（主鍵兩欄、外鍵；專案刪除時連帶刪掉這一列，工作室刪除時一起刪）。
- 開 session：新增「依 Provider 解析」的路徑：用 `ProviderConfig.Launch()` 與工作室的模型、強度建 backend，外面一樣包 `Logged`；`ai_runs.agent` 記 Provider 名稱，`studio_id`／`studio_name` 照舊。移除 `studioAgent` 常數，工作室不再查 `config.Agents`，也不用 `AgentHomes`。
- 權限：`HomeGate` 的 home 是工作室資料夾、accessible 是工作室的專案；可寫與否照專案本身的設定。
- 編輯：`PATCH /api/studios/{id}` 可改用途、Provider、窗口模型與強度、專案；有執行中的窗口時也可以改，下一次指派才生效。名稱不在這次可改。
- 控制台：新增與編輯表單多「AI Provider」下拉（只列 kind 為 claude-code 的 Provider）與「專案」複選（列出所有專案，可寫的標示「可寫」）；工作室詳情顯示 Provider 與專案。
- 既有沒有 Provider 的工作室：清單照常顯示，詳情提示「請先選擇 AI Provider」，指派回 409。
