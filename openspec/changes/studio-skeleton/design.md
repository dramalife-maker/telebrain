## Context

- `domain/agent.Session` 有 `Prompt`、`Cancel`、`Close`；`OpenOptions` 有 `Cwd`、`OnEvent`、`Gate`、`Model`、`Effort`、`MCPServers`、`AskBeforeEveryTool`、`SystemPrompt`，每個 session 開的時候各自帶模型與強度。
- `services/mcp.RunRegistry` 發每次執行一把的 run token，結束就撤銷；工具依 token 的種類決定能不能用。
- 無人值守時的權限由 `services/scheduler` 的 unattended gate 與大腦的 `HomeGate` 管；codex 不受權限閘控制，cursor、agy 只有 ToolGate（docs/subsystems/agents.md）。
- followup 結果交給大腦時用 `domain/followup.ResultPrompt`，內容包在 `untrusted.Block` 裡。
- 控制台即時更新走 `services/events` 的 SSE，用 `domain/event.Topic` 分類。
- `services/agent.ModelLister.ReadModels` 列出某個 agent profile 的模型。
- 目前沒有全域的 AI 並發上限。
- PR #19（已合併）加了 `ai_runs`（每回合一筆、保留 90 天）與 RunKind 用途分類，排程帶編號與名稱；它的 change `ai-usage-page` 還沒封存。

## Goals / Non-Goals

Goals：一個工作室能從控制台收到任務，窗口開 worker、worker 推事件、窗口交一則短回報給協調者；擁有者在控制台看得到每個 session 的狀態，能硬停任何一個；上限由 Go 管。

Non-Goals：見 proposal。

## Decisions

### 資料

- `studios`：`id`（`ST-<n>`，照 entity-id-prefix）、`name`（1–40 字，不分大小寫唯一）、`purpose`（0–200 字）、`window_model`、`window_effort`（空字串＝全域設定）、`status`（`active`；`paused` 留給第二步）、`created_at`、`updated_at`。agent 第一版固定 `claude-code`，不存欄位。
- `studio_sessions`：`id`、`studio_id`、`role`（`window`／`worker`）、`parent_id`（worker 指向它的窗口）、`task`（任務標題，≤100 字）、`model`、`effort`、`acp_session_id`、`status`（`idle`、`running`、`blocked`、`done`、`failed`、`stopped`）、`started_at`、`ended_at`、`last_event_at`。
- `studio_events`：`id`、`studio_id`、`session_id`、`kind`（`assigned`、`started`、`progress`、`blocked`、`done`、`failed`、`interrupted`、`stopped`、`report`）、`summary`（≤200 字）、`report_json`（只有 `report` 有）、`delivered_at`（回報交給協調者的時間）、`created_at`。
- 清理：沿用 PR #19 用量清理的節奏，啟動 1 分鐘後與每 24 小時刪 90 天前的 `studio_events`；已結束超過 90 天的 `studio_sessions` 一起刪。

### 工作室資料夾與 skill

- 資料夾：`<agent home>/studios/<studio id>/`，建立工作室時建立；窗口與 worker 的 `Cwd` 都是它。
- skill：擁有者自己放在 `<資料夾>/.claude/skills/<名稱>/SKILL.md`。claude-code 從 `Cwd` 的 `.claude/skills` 載入專案 skill；這點要在實作時實測（tasks 1.4），沒載入就改成在 `SystemPrompt` 列出 skill 位置。
- 窗口開場 prompt 固定：說明它是工作室窗口、照工作室流程 skill 做、能用的工具與回報字數限制，接著是擁有者的任務原文。

### 指派與 session

- `POST /api/studios/{id}/assign`（任務 1–2000 字）：檢查上限，開窗口 session（`role=window`、`model`／`effort` 取工作室設定），寫 `assigned` 與 `started` 事件，送開場 prompt。每次指派都新開窗口；同一個工作室同時只能有一個執行中的窗口，有的話回 409。
- 窗口與 worker 都用 claude-code、`AskBeforeEveryTool` 關閉、`Gate` 用無人值守閘門：只能在工作室資料夾讀寫，不能用 `send_message`，沒有對外動作的工具。
- 每回合用 `agent.WithRunKind`：窗口 `studio_window`，worker `studio_worker`，並帶工作室 id 與名稱（照 PR #19 帶排程編號與名稱的做法），用量頁就能分工作室看。

### MCP 工具與 run token

- `RunRegistry` 多兩種 run：`BeginStudioWindow(sessionID)` 與 `BeginStudioWorker(sessionID)`；token 在 session 結束或停止時撤銷。
- 窗口 token 只能用 `studio_spawn`、`studio_report`；worker token 只能用 `studio_event`。其他工具（含 `send_message`）一律拒絕。
- `studio_spawn(task, model?, effort?)`：`task` 1–2000 字；`model` 必須在 `ModelLister.ReadModels("claude-code")` 的清單裡，`effort` 必須是 claude-code 支援的強度，否則回錯誤；沒帶就用全域設定。上限不通過回錯誤並說明是哪一條。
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
- 逾時：session 開始後 60 分鐘還沒結束，Go 照停止的步驟處理，狀態 `failed`，事件摘要「逾時」；worker 逾時一樣通知窗口。

### 上限

- 全部工作室同時執行中的 session（含窗口）最多 3 個；每個工作室同時最多 2 個 worker；單一 session 最長 60 分鐘。
- 指派與 `studio_spawn` 前檢查，超過就拒絕（API 回 409、工具回錯誤），不排隊。
- 數值寫成 `domain/studio` 的常數；第二步再看要不要改成設定。

### 控制台

- 頂端導覽在「用量」與「設定」之間加「工作室」（`view=studios`、`section=<studio id>`）。
- 左欄工作室清單：名稱、狀態（閒置／工作中／卡住）、執行中 session 數、需要你決定的徽章；「新增工作室」表單（名稱、用途、窗口模型、窗口強度）。
- 右側：「指派任務」按鈕與輸入框；窗口卡片在上、worker 卡片在下，各有狀態、任務、最後一筆事件、已跑多久、「停止」；下方是這個工作室的回報歷史。
- 即時更新：SSE topic `studios`，推 session 狀態與新事件（不推文字輸出）。

## Risks / Trade-offs

- claude-code 是否從 `Cwd` 載入 `.claude/skills` 還沒實測；沒有的話改用 `SystemPrompt` 指出 skill 位置。
- 全部 3 個 session 的上限下，一個工作室開滿 2 個 worker 時，其他工作室不能再指派；超過就拒絕，不排隊。
- 回報送進 home session 會跟擁有者的對話搶同一個大腦回合；沿用 followup 結果的排隊方式。
