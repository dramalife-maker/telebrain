## 1. 資料與設定

- [x] 1.1 依 design「已提過的紀錄（dev:dba 已審）」新增 migration 與 repository。驗證：migration 測試（暫存 DB）涵蓋兩表與索引、CHECK（含拒絕 UTC 格式時間）、跑兩次無變化；30 天清理測試。
- [x] 1.2 依 design「設定」加四個開關與新安裝預設值。驗證：設定測試涵蓋新安裝預設（開、08:00-21:00、前兩項開）與既有設定讀取（開關與時段不變、四項為 false）。

## 2. 檢查與 tick

- [x] 2.1 [after: 1.2] 落實「Heartbeat preset checks」（design「檢查（domain，純函式）」）。驗證：`Evaluate` 表格測試涵蓋「Todo due soon is found」「Informational and todo-linked Advice are not stale」「Preview only once a day」、逾期、due_today 只在當天第一次、只有日期的 due_at 在當天不算逾期（design「待辦的到期欄位」）、stuck 72 小時邊界、聊天名稱清理與截斷、不含摘要。
- [x] 2.2 [after: 1.1, 2.1] 落實「HEARTBEAT.md gates and drives each heartbeat」「Heartbeat reports each finding once per state」「Heartbeat merges findings and caps daily messages」（design「Tick 流程」與過濾、寫入時機）。驗證：服務測試涵蓋「Missing file and no preset findings skip the tick」「Missing file with a preset finding still runs」「File with content is embedded in the prompt」「Same finding is not repeated」「Escalation is reported」「Stale Advice reminded once next day」「Two findings make one message」「Daily cap stops turns」、Silent 不寫紀錄、一則最多 10 件。

## 3. 設定頁

- [x] 3.1 [after: 2.2] 落實「Heartbeat defaults and settings section」（design「設定頁」），版面照 `dist/proto/heartbeat.html` ①；新增 `GET /api/heartbeat/today`。驗證：`scripts/test-views.cjs` 涵蓋「Existing installation is not switched on」（提示出現）、「Prompt turns on the defaults」、先不要後不再顯示、今日 n/20；controller 測試 today API。

## 4. 文件與整體驗證

- [x] 4.1 [after: 3.1] `AGENTS.md` 心跳段落改寫（預設檢查、防重複、上限）；預設 briefing 的心跳工具說明順帶提到預設檢查；`CHANGELOG.md` Added 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`scripts/test-views.cjs` 與契約測試全綠。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者在設定頁按提示打開預設檢查，一天內收到合併的提醒（快到期或收件匣積壓），同一件事沒有重複提醒。（擁有者已驗收 2026-12-07（四項檢查已由 pm1 依擁有者要求以設定 API 全開，時段 08:00-21:00））
