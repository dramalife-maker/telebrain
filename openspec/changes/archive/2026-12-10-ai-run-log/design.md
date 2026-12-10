## Context

背景 AI 呼叫盤點（2026-12-10）：
- 一次性回合：`IsolatedTurn.Run`（services/agent/isolated.go:41）— 建議分析／重新評估／結案（services/inbox/advice_agent.go:66,81,86,90-112）、摘要分類（services/inbox/classifier.go:37-75）、習慣學習、排程草稿（application/scheduledraft/scheduledraft.go:131）、待辦同步建議（services/todosync/suggest.go:36）。
- 新 session 一次性執行：排程任務（services/scheduler/agent.go:23-84）、followup 輪詢（services/scheduler/followup.go:52-201）。
- 既有 session 上的回合：主對話一般回合、心跳（services/brain/heartbeat.go:17-69）、記憶通知（services/brain/memory_notice.go:30-60）、followup 結果（services/brain/followup.go:32-68）、開 session 的靜默回合與關閉前摘要（services/brain/brain.go:301-380,414-453,467-498,565-597）、建議討論（services/brain/advice.go:91-182）、同事群組（services/coworker/service.go:164-249,319-401）。
- 目前日誌：Info 等級寫到 `<db 目錄>/logs/telebrain.log.YYYY-MM-DD`，保留 7 天；只有 `spawning ACP agent`（services/agent/acp/backend.go:133），Codex 不記。

## Decisions

### 日誌格式

- 每個 AI 回合結束（成功、失敗、逾時都算）寫一行 slog Info：
  `msg="ai run" kind=<代碼> agent=<agent 名稱> model=<模型，空白為 default> effort=<effort，可空白> duration_ms=<整數> ok=<true|false>`
- backend 回報 token 用量時另加 `input_tokens`、`output_tokens`、`cache_read_tokens`、`cache_write_tokens`（有哪個記哪個）；沒有回報就不寫這些欄位。實作時查 ACP `session/prompt` 回應與 Codex 事件是否帶用量，結果寫進 CHANGELOG 下方或回報。
- 不記提示、回覆、chat id、訊息內容。

### 工作種類代碼（固定字串）

| 代碼 | 工作 |
|---|---|
| `advice_analysis` | 收件匣建議分析 |
| `advice_reeval` | 建議重新評估、結案判斷、群組重新評估 |
| `advice_autoask` | 自動詢問 |
| `advice_discussion` | 建議討論回合 |
| `digest_classify` | 摘要分類 |
| `habit_learning` | 習慣學習 |
| `heartbeat` | 心跳回合 |
| `memory_notice` | 記憶通知 |
| `followup_result` | followup 結果交給主對話 |
| `followup_poll` | followup 輪詢 agent |
| `schedule` | 排程任務（含興趣摘要） |
| `session_open` | 開 session 的靜默回合 |
| `session_summary` | 關閉前摘要 |
| `chat` | 使用者與協調者的一般回合 |
| `coworker` | 同事群組回合 |
| `schedule_draft` | 排程草稿 |
| `todosync_suggest` | 待辦同步建議 |

- 代碼集中定義在一處（例如 domain/agent 的常數），呼叫點只用常數。
- 沒指定種類的回合記 `kind=unknown`，測試必須確保上表每個呼叫點都有指定。

### 寫在哪

- 一次性回合：`IsolatedTurn` 加 `Kind` 欄位，由 `Run` 記錄。
- 既有 session 回合：在送 prompt 的共用路徑加一層記錄（實作者選最少改動的位置，例如包裝 `Session.Prompt` 或 brain 送 prompt 的共用函式），種類由呼叫端傳入。
- 排程與 followup 的新 session：在其執行函式記錄。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - services/agent 單元測試：成功、失敗、逾時各寫一行，欄位齊全，不含提示文字；有用量時含 token 欄位、沒有時不含。
  - 每個呼叫點的測試或表格測試確認 kind 正確（至少：advice_analysis、digest_classify、heartbeat、schedule、followup_poll、chat、session_summary）。
  - 契約測試（`GOWORK=off`）。
- **事後用法**：擁有者或 pm1 以 `Select-String 'msg="ai run"'` 依 kind／model 統計，一週後決定是否開背景模型設定。