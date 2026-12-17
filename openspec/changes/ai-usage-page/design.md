## Context

- `services/agent/runlog.go` 的 `Logged(backend, agentName)` 包住每一個後端；每一回合結束時 `loggedSession.record` 寫一行 `ai run`：`kind`（`domain.RunKindOf(ctx)`）、`agent`、`model`（沒指定是 `default`）、`effort`、`duration_ms`、`ok`，後端有回報才帶 `input_tokens`、`output_tokens`、`cache_read_tokens`、`cache_write_tokens`。
- token 來源：
  - ACP（claude-code、cursor、agy）：`session/prompt` 回應的 `usage`（`inputTokens`、`outputTokens`、`cachedReadTokens`、`cachedWriteTokens`）。claude-agent-acp 有送；Cursor 與 Antigravity 有沒有送尚未確認。
  - Codex：`turn.completed` 的 `usage`，`input_tokens` 包含快取，另有 `cached_input_tokens`。目前原樣放進 `domain.Usage`，所以 Codex 的 `InputTokens` 與 ACP 的口徑不同。
- 工具事件：ACP 的 `tool_call` 通知、Codex 的 `command_execution`、`file_change`、`mcp_tool_call`、`web_search`（依 item id 去重）都會送 `domain.EventTool` 給 `OpenOptions.OnEvent`；沒有設 `OnEvent` 時 ACP 直接略過。
- 排程：`services/scheduler/agent.go` 的 `runAgent` 有 `row.ID` 與 `row.Title`，送出時只帶 `RunSchedule`，所以分不出是哪個排程。
- 主控台頂端導覽目前 6 個工具；`view` 與 `section` 記在網址。
- 沒有既有的用量資料可以回補：日誌只留 7 天，而且不打算解析日誌。

## Goals / Non-Goals

Goals：每回合一筆可查詢的用量紀錄；主控台一頁看今天／近 7 天／近 30 天的次數、失敗、token、工具呼叫、耗時，依用途（排程拆到每一個）與後端／模型拆開；沒回報的 token 誠實標出來。

Non-Goals：見 proposal。

## Decisions

### 資料表 `ai_runs`

| 欄位 | 型別 | 說明 |
| --- | --- | --- |
| `id` | INTEGER PK AUTOINCREMENT | |
| `ended_at` | TEXT `+08:00` | 回合結束時間，彙總與清理都用它 |
| `kind` | TEXT NOT NULL | RunKind 代碼 |
| `schedule_id` | INTEGER NULL | 只有 `kind = schedule` 有 |
| `schedule_title` | TEXT NULL | 執行當下的排程名稱快照 |
| `agent` | TEXT NOT NULL | 跟日誌行同一個值 |
| `model` | TEXT NOT NULL | 沒指定是 `default` |
| `effort` | TEXT NOT NULL DEFAULT '' | |
| `duration_ms` | INTEGER NOT NULL | |
| `ok` | INTEGER NOT NULL CHECK (0/1) | 失敗與逾時都是 0 |
| `input_tokens` | INTEGER NULL | 不含快取的輸入 |
| `output_tokens` | INTEGER NULL | |
| `cache_read_tokens` | INTEGER NULL | |
| `cache_write_tokens` | INTEGER NULL | |
| `tool_calls` | INTEGER NOT NULL DEFAULT 0 | |

- 索引：只有 `(ended_at)`。讀期間、最早一筆與清理都只用它；依用途拆分在 Go 裡做，不查 `kind`。
- 不存提示、回答、session id、聊天 id、訊息或錯誤內容；跟日誌行同一條界線。
- `schedule_id` 不設外鍵：排程刪掉後舊紀錄留著，用快照的名稱顯示。

### 什麼叫「已回報」

- 一筆紀錄只要 `input_tokens` 或 `output_tokens` 有值就算已回報；兩個都是 NULL 就算「未回報」。
- 已回報的紀錄裡個別 NULL 的欄位當 0 加總（例如沒送快取寫入）。
- 總 token = 輸入 + 輸出 + 快取讀取 + 快取寫入，只加已回報的紀錄。
- 不估算、不用字數換算、不拿同後端的平均補。

### token 口徑

- `domain.Usage` 多一個 `InputIncludesCache bool`。Codex 的 `turn.completed` 轉換時設 true。
- 寫入 `ai_runs` 時，`InputIncludesCache` 而且兩個值都有，就存 `input_tokens = InputTokens - CacheReadTokens`（小於 0 時存 0）；否則原樣。
- `ai run` 日誌行照舊寫後端回報的原值，不改 ai-run-log 的行為。
- ACP 的 `inputTokens` 視為不含快取（Anthropic 慣例）。實作時用 `services/agent/acp` 的假 agent 測試鎖住這個假設。

### 工具呼叫次數

- `loggedBackend.Open`／`Resume` 把 `options.OnEvent` 換成一個包裝：遇到 `domain.EventTool` 就把 session 上的計數加一，再呼叫原本的回呼（原本是 nil 就不呼叫）。
- `Prompt` 開始時先把計數歸零：Cursor 與 Antigravity 用 `session/load` 接回對話，會重播舊的工具通知，不能算進接回後的第一回合。
- `record` 讀出計數寫進 `tool_calls`，然後歸零。一個 session 同時只跑一回合（既有行為），計數用 atomic 即可。
- 影響：ACP 原本在 `OnEvent` 為 nil 時略過的工具通知，現在會走到包裝；包裝只數數，不做其他事。

### 排程標記

- `domain/agent` 加 `WithScheduleRef(ctx, id int64, title string)` 與 `ScheduleRefOf(ctx)`。
- `services/scheduler/agent.go` 的 `runAgent` 在 `WithRunKind(ctx, RunSchedule)` 旁邊加這個。
- 其他 kind 不帶，`schedule_id`／`schedule_title` 為 NULL。
- 排程的 followup（`followup_poll`、`followup_result`）不拆到個別排程，照 kind 一列。

### 寫入

- `Logged` 多收一個 `usage.Recorder`（介面：`Record(ctx, domain.Run) error`），`record` 寫完日誌行後呼叫，用與呼叫端無關的 context（`context.WithoutCancel`），回合被取消時紀錄仍然寫得進去。
- 背景寫入：組裝處接的 Recorder 是 `services/usage.Writer`。`Record` 只把一筆放進佇列（最多 256 筆）就返回，資料庫被鎖住也不會拖慢回覆；`Run` 在背景一筆一筆寫，每筆 5 秒逾時。佇列滿了 `Record` 回錯誤。關閉時 `App.Run` 先等 supervisor 停下，再讓 Writer 把佇列寫完才返回，之後才關資料庫。
- 寫入失敗或佇列滿：記一行 Warn（`ai run not stored`，帶 kind 與錯誤），不重試，回合照常回傳原本的結果與錯誤。
- 測試與沒有資料庫的路徑（例如 setup wizard）傳 nil Recorder，只寫日誌行。

### 清理

- `usage.Pruner`：啟動後 1 分鐘清一次，之後每 24 小時清一次，刪 `ended_at` 早於現在減 90 天的紀錄。
- 每次清理記一行 Info（刪了幾筆）。清理失敗記 Warn，下一輪再試。
- 90 天寫成常數，不做設定。

### 用量 API

`GET /api/usage?range=today|7d|30d`（沒給或不認得就是 `7d`），一律用台灣時間（UTC+8）：

- `today`：今天 00:00 到現在；`7d`：今天加前 6 天；`30d`：今天加前 29 天。
- 回應：

```json
{
  "range": "7d",
  "since": "2026-12-11T00:00:00+08:00",
  "first_recorded_at": "2026-12-18T09:02:11+08:00",
  "totals": {
    "runs": 412, "failed": 6, "tool_calls": 1290, "avg_duration_ms": 18400,
    "tokens": { "input": 120000, "output": 45000, "cache_read": 900000, "cache_write": 30000, "total": 1095000 },
    "unreported_runs": 37
  },
  "by_source": [
    { "key": "schedule:12", "kind": "schedule", "label": "排程 S-12（每日早報）", "runs": 7, "failed": 0,
      "tool_calls": 40, "avg_duration_ms": 52000, "tokens_total": 210000, "unreported_runs": 0 }
  ],
  "by_backend": [
    { "agent": "claude-code", "model": "default", "runs": 300, "failed": 4, "avg_duration_ms": 16000,
      "tokens_total": 990000, "unreported_runs": 0 }
  ],
  "series": [ { "bucket": "2026-12-17", "runs": 70, "tokens_total": 180000, "unreported_runs": 5 } ]
}
```

- `tokens_total` 在該列整段期間全部未回報時是 `null`。
- `first_recorded_at` 是整張表最早一筆的時間（沒有紀錄時 `null`），畫面用它說明從什麼時候開始記。
- `by_source` 依 `runs` 由多到少；`key` 是 `kind`，排程是 `schedule:<id>`。排程的 `label` 用該排程在期間內最新一筆的 `schedule_title`。
- `series`：`today` 每小時一格（`bucket` 是 `HH:00`），從 `00:00` 列到現在這一小時；其餘每天一格（`YYYY-MM-DD`），列到今天。沒有呼叫的格子也列出、數字為 0。
- 期間與分格都先把 `ended_at` 換成台灣時間再算，不直接切存的字串。
- `avg_duration_ms` 只平均成功的回合（`ok = 1`），失敗與逾時不算；沒有成功的回合時是 `null`。
- `by_backend` 依 `runs` 由多到少。

### 用途名稱

| kind | 顯示 |
| --- | --- |
| `chat` | 主對話 |
| `session_open` | 開新對話 |
| `session_summary` | 對話摘要 |
| `heartbeat` | 心跳 |
| `schedule` | 排程 S-&lt;id&gt;（&lt;名稱&gt;） |
| `schedule_draft` | 排程草稿 |
| `followup_poll` | 跟進輪詢 |
| `followup_result` | 跟進結果 |
| `digest_classify` | 收件匣摘要分類 |
| `advice_analysis` | 建議分析 |
| `advice_reeval` | 建議重新評估 |
| `advice_discussion` | 建議討論 |
| `habit_learning` | 習慣學習 |
| `memory_notice` | 記憶提醒 |
| `coworker` | 同事群組 |
| `todosync_suggest` | 待辦同步建議 |
| `unknown` 與不認得的代碼 | 其他 |

名稱放在 `domain/usage`，API 回 `label`，前端不自己對照。新增 RunKind 時要一起加名稱（測試檢查每個常數都有名稱）。

### 用量頁

- 導覽：`總覽`、`行事曆`、`收件匣`、`自動化`、`情境`、`用量`、`設定`。`view=usage`，期間記在 `section`（`today`、`7d`、`30d`，預設 `7d`）。
- 沒有選到用量時整個 `#view-usage` 不佔版面（`[hidden]` 必須是 `display: none`）。
- 390px 寬：用途欄最窄約 8 個中文字，表格在自己的框裡橫向捲動；長條圖的日期標籤放不下時從最新那格往回隔格標，不互相重疊；長條圖放不下時在框內橫向捲動，畫出來時停在最新那端。
- 版面：單欄，不用 list-detail。由上到下：
  1. 標題 `AI 用量` 與期間切換 `今天`／`近 7 天`／`近 30 天`。
  2. 四張卡：`呼叫次數`（下方「失敗 n 次」）、`token`（只加已回報；快取讀取大於 0 時下方「其中快取讀取 n」，有未回報時再一行「另有 n 次未回報」）、`工具呼叫`、`平均耗時`（只算成功的回合，秒，一位小數；沒有成功的寫 `—`）。
  3. `依用途` 表格：用途、次數、失敗、token、工具、平均耗時。
  4. `後端與模型`：每個 agent · model 一列，次數、token、平均耗時。
  5. 趨勢長條圖：每格一條，高度是呼叫次數；滑過或聚焦顯示次數與 token。
- token 欄：`tokens_total` 是 null 寫 `未回報`；有值而且 `unreported_runs > 0` 寫數字並附 `（n 次未回報）`；否則只寫數字。大數字用 `1.2M`、`45K`。
- 空狀態：期間內沒有紀錄時顯示 `這段期間沒有 AI 呼叫`；表裡完全沒有紀錄時改成 `升級後開始記錄，之後的 AI 呼叫會顯示在這裡`。
- 頁尾一行灰字：`從 <first_recorded_at 的 M/D> 開始記錄，保留 90 天；沒回報 token 的後端不估算。`
- 不自動重新整理；切回這個分頁或切換期間時重新讀。

## Risks / Trade-offs

- 每回合多一次 SQLite 寫入：每回合一筆、量很小，同步寫在回合結束後；失敗不影響回合。
- Cursor／Antigravity 可能都是「未回報」：這是決定 3 的預期結果，頁面會照實顯示。
- 包裝 `OnEvent` 讓 ACP 多處理工具通知：只數數，不改既有事件流程，用既有的 ACP 測試確認行為不變。
- 排程名稱是快照：改名後舊紀錄顯示期間內最新一筆的名稱，同一個排程不會拆成兩列。
