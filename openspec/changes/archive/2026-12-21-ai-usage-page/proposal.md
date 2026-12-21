## Why

telebrain 每一回合 AI 呼叫目前只寫一行 `ai run` 日誌（ai-run-log），不進資料庫，日誌只留 7 天。擁有者看不出哪個排程、哪種背景工作最常叫 AI、花了多少 token、哪個後端比較慢，要估用量只能自己翻日誌檔。

擁有者 2026-12-17 看到別人的 agent 主控台有「LLM 用量分析」：今天／近 7 天／近 30 天切換、總呼叫數（含失敗）、token、工具呼叫、平均耗時，下面依用途（主對話、每日摘要、各個排程）和後端／模型拆開。他想要 telebrain 也有。

擁有者的決定（2026-12-17，逐題）：

1. 存放：新資料表，每回合一筆（不是讀日誌檔，也不是每日彙總）。保留 90 天。
2. 位置：主控台頂端新分頁（第 7 個）。
3. 沒回報 token 的後端：標「未回報」，不估算。
4. Mini App：先不加，只做主控台。
5. 一鍵切換後端的按鈕：不加，照舊在設定頁或 Telegram `/agent` 切換。

別人主控台上的「報告歷史」這次也不做。

## What Changes

- 新資料表 `ai_runs`：每一回合 AI 呼叫結束時寫一筆，欄位是時間、用途（RunKind）、排程編號與當時的名稱（只有排程有）、agent、model、effort、耗時、成功與否、四種 token（後端沒回報就是 NULL）、工具呼叫次數。不存提示、回答、聊天 id 或任何訊息內容。
- 寫入跟現有 `ai run` 日誌行在同一個地方（`services/agent/runlog.go`），日誌行照舊。寫入失敗只記警告，不影響這一回合。
- 工具呼叫次數：包裝每一回合的事件回呼，數 `EventTool`。
- 排程：排程執行時在 context 帶排程編號和名稱，用量頁把每個排程拆成一列，顯示 `排程 S-<id>（<名稱>）`。
- token 統一口徑：`input_tokens` 一律存「不含快取」的輸入；Codex 回報的輸入包含快取，寫入時減掉快取讀取。
- 每天清掉 90 天前的紀錄（啟動時清一次，之後每 24 小時一次）。
- 新 API `GET /api/usage?range=today|7d|30d`：總數、依用途、依後端與模型、趨勢。
- 主控台頂端導覽多一個 `用量` 分頁，放在 `情境` 與 `設定` 之間：
  - 今天／近 7 天／近 30 天切換。
  - 四張總數卡：呼叫次數（含失敗數）、token（只加已回報的，附「n 次未回報」）、工具呼叫、平均耗時。
  - 依用途表格、後端／模型分布、每日（今天則是每小時）長條圖。
  - 某用途或某後端整段期間都沒回報 token 時，token 欄寫「未回報」；部分回報時寫已回報的總和並附「n 次未回報」。不做任何估算。
- 不回補：升級前的日誌不匯入，用量頁從升級那天開始累積，頁面上註明。

## Non-Goals

- Mini App 的用量分頁（決定 4）。
- 主控台切換後端的按鈕（決定 5）。
- 報告歷史。
- 估算沒回報的 token（決定 3）。
- 金額換算、預算或用量上限提醒。
- 從日誌檔回補舊資料。
- 改變 `ai run` 日誌行的內容或保留天數。

## Capabilities

### New Capabilities

- `ai-usage`：每回合用量紀錄、排程標記、工具次數、token 口徑、90 天清理、用量 API 與主控台用量頁。

### Modified Capabilities

- `control-console-shell`：修改「Top navigation bar」，導覽多一個 `用量`。

## Impact

- Affected specs: ai-usage（新）、control-console-shell
- Affected code:
  - 領域：domain/agent/run.go（排程標記的 context、`Usage` 標示輸入是否含快取）、新檔 domain/usage（用量紀錄、彙總規則、用途名稱）
  - 資料：migration 新增 `ai_runs` 與索引；新檔 database/repository/ai_run.go（寫入、彙總查詢、清理）
  - 服務：services/agent/runlog.go（寫入、包裝事件回呼數工具）、services/agent/codex/events.go（標示輸入含快取）、services/scheduler/agent.go（帶排程標記）、清理的定時工作
  - API：application/usage、controllers/usage、routers/console.go
  - 畫面：views/index.html、views/js/shell/nav.js、views/js/shell/url.js、新檔 views/js/usage/*.js、views/css/pages.css
- 測試與文件：domain/usage、database/repository、services/agent 的單元測試；contract-tests（用量 API）；scripts/test-views.cjs；docs/subsystems 加用量一節；CHANGELOG.md
