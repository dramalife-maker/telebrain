## Context

- `services/heartbeat/heartbeat.go` 的 `Tick` 依序判斷：設定關閉、時段外、清單空，三者任一成立就跳過；否則用 `RunHeartbeat(ctx, BuildPrompt(checklist))` 在主對話跑一次。
- `RunHeartbeat` 的 `Outcome`：
  - `Silent`：回覆 `HEARTBEAT_OK`，不發訊息。
  - `Delivered`：有發訊息。
  - `Failed`、`Busy`：沒發出去。
- 設定：`HeartbeatConfig{Enabled, IntervalMinutes, ActiveHours}`，預設值由 `newDefaultHeartbeat()` 給（只有間隔 30）。
- 心跳工具 `heartbeat_list/add/remove` 管理 `HEARTBEAT.md`。
- 資料來源：
  - 待辦：`todos` 的 `status`、`due_at`（只有日期或日期時間兩種格式，見下）、`updated_at`。
  - 建議：`inbox_advice_batches` 的 `status`、`kind`、`todo_ref`、`sent_at`、`dismissed_at`、`resolved_at`。
  - 行事曆：與 `/api/calendar` 同一個查詢。

## Decisions

### 設定

- `HeartbeatConfig` 加 `CheckDue`、`CheckInbox`、`CheckStuck`、`CheckPreview`（bool，`json:"check_due"` 等）。
- **新安裝**（first-run 範本、`newDefaultHeartbeat`）：`Enabled: true`、`ActiveHours: "08:00-21:00"`、`CheckDue: true`、`CheckInbox: true`。
- **既有安裝**：已存的設定沒有這四個鍵，讀出來是 false；`Enabled`、`ActiveHours` 照舊。不寫遷移。

### 檢查（domain，純函式）

```go
type Finding struct {
    Kind    string // due_soon | overdue | due_today | inbox_stale | stuck | preview
    Subject string // "todo:42" | "advice:215" | "preview:2026-12-07"
    Facts   string // 給 AI 的一行事實
}
func Evaluate(now time.Time, cfg HeartbeatConfig, data Snapshot) []Finding
```

- 時間一律用台灣時間（`pkg/taipei`）。
- **`check_due`**（`status` 是 `open` 或 `doing`），依 `due_at` 的格式分兩種：
  - 有時間（25 字元）：0 < 到期 − 現在 ≤ 2h 算 `due_soon`；到期 < 現在算 `overdue`。
  - 只有日期（10 字元）：日期 < 今天算 `overdue`；日期 == 今天算 `due_today`，只在「今天第一次跑到的 tick」產生。
- **`check_inbox`**：`status = 'sent'`，沒有略過、沒有解決，`kind = 'action'`（或沒有 kind），`todo_ref IS NULL`，而且 `sent_at < 現在 − 4h`。
- **`check_stuck`**：`status = 'doing'`，而且 `updated_at < 現在 − 72h`。
- **`check_preview`**：現在 ≥ 08:00，而且今天還沒有記錄過 `preview:今天`。Facts 是今天的待辦（時間與標題）和排程（時間與名稱）。
- **Facts 內容**：
  - 待辦：標題與時間。
  - 建議：編號、聊天名稱。聊天名稱先過 `untrusted.Sanitize`，再截 30 字。
  - 不放建議摘要與事實。

### 已提過的紀錄（dev:dba 已審）

```sql
CREATE TABLE IF NOT EXISTS heartbeat_notices (
  subject TEXT NOT NULL CHECK (subject <> ''),
  kind TEXT NOT NULL CHECK (kind IN ('due_soon','overdue','due_today','inbox_stale','stuck','preview')),
  last_notified_at TEXT NOT NULL CHECK (last_notified_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00'),
  PRIMARY KEY (subject, kind)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS heartbeat_deliveries (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  delivered_at TEXT NOT NULL CHECK (delivered_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00')
);
CREATE INDEX IF NOT EXISTS idx_heartbeat_deliveries_at ON heartbeat_deliveries (delivered_at);
```

- 時間一律用 `stamp()`（台灣時間 +08:00），2h／4h／72h 的界線都在 Go 用 `stamp()` 算好再綁定，不用 SQLite 的 `datetime()`／`date()`（會轉 UTC）。
- upsert（和新增 delivery 在同一個交易）：`INSERT INTO heartbeat_notices(subject,kind,last_notified_at) VALUES(?,?,?) ON CONFLICT(subject,kind) DO UPDATE SET last_notified_at=excluded.last_notified_at`。
- 今日筆數：`SELECT count(*) FROM heartbeat_deliveries WHERE delivered_at >= ? AND delivered_at < ?`（今天、明天的 `00:00:00+08:00`）。「今天以前提過」：`last_notified_at < 今天 00:00:00+08:00`。
- 資料量小，偵測查詢不加索引。

### 待辦的到期欄位（DBA 提醒）

`todos` 沒有 `due_date` 欄位。到期都存在 `due_at`，有兩種寫法：

- 只有日期：`YYYY-MM-DD`（10 字元）。
- 有時間：`YYYY-MM-DD HH:MM:SS+08:00`。

檢查時要用 `length(due_at) = 10` 分開兩種，或在 Go 判斷。不能直接拿 `due_at < 現在` 跨兩種格式比較：`'2026-12-07' < '2026-12-07 09:00:00+08:00'` 會因為前綴而成立，結果只有日期的待辦一整天都會被當成逾期。下文的「到期日」指 `due_at` 的日期部分。

**過濾規則**：同一個 `(subject, kind)` 沒有紀錄的發現，照常報告。已經有紀錄的：

- `kind` 是 `overdue`、`inbox_stale`、`stuck`，而且 `last_notified_at` 的日期早於今天，就再報告一次。
- 其他情況都不報告。

**寫入時機**：只有 turn 的結果是 `Delivered` 時，才 upsert 報告過的發現，並新增一筆 delivery。`Silent`、`Failed`、`Busy` 都不寫，下次 tick 會再試。

**清理**：每天第一次 tick 時，刪除 30 天前的 notices 與 deliveries。

### Tick 流程

1. 設定關閉 → 跳過；時段外 → 跳過（不變）。
2. 今天的 `heartbeat_deliveries` 已有 20 筆 → 跳過，結果記為新的 `DailyCapReached`。
3. 讀 `HEARTBEAT.md`，執行 `Evaluate`，再用 notices 過濾。
4. 沒有發現、清單也是空的 → 跳過，結果 `EmptyChecklist`（沿用）。
5. 組 prompt：
   - 心跳前言。
   - 「系統找到的事（事實，請合成一則簡短提醒；沒必要提醒就回 HEARTBEAT_OK）」列表。
   - 語氣要求（擁有者 2026-12-07 指定）：「語氣清楚直接；條列、讓人一眼能掃完；不誇大、不用聳動或標題黨的字眼。」
   - 清單有內容時附上清單全文。
6. `RunHeartbeat`；結果是 `Delivered` 才寫 notices 與 delivery。

### 設定頁

- 依原型 `dist/proto/heartbeat.html` ①：
  - 總開關、間隔、作用時段。
  - 四個勾選，各附一句規則說明，前兩項標「預設開」。
  - 自訂項目文字框：讀寫 `HEARTBEAT.md`，沿用心跳工具背後的同一個讀寫。
  - 「今天已發 n/20 則」：新增 `GET /api/heartbeat/today` 回 `{delivered, cap: 20}`。
- **升級提示**：心跳關閉、或四個勾選全關時顯示。
  - 按「打開」：在表單上勾選心跳與前兩項，再由使用者儲存。
  - 按「先不要」：記在 `localStorage`，不再顯示。

## Implementation Contract

- **行為**：見 heartbeat spec delta。
- **介面／資料**：
  - 四個設定鍵與新預設值。
  - `heartbeat_notices`、`heartbeat_deliveries` 兩張表。
  - `GET /api/heartbeat/today`。
  - 新的 tick 結果 `DailyCapReached`。
- **驗收**：
  - domain `Evaluate` 表格測試：每種狀態的邊界，含 2 小時與 4 小時的門檻、今天第一次、時段外。
  - 過濾與寫入規則測試：
    - 同一狀態不重複。
    - 狀態升級會報告。
    - 隔天再提一次。
    - `Silent` 不寫紀錄。
    - 上限 20。
  - 服務測試：清單空但有發現時會跑；都沒有時不跑。
  - 設定預設值測試：新安裝與既有安裝。
  - migration 測試（暫存 DB）。
  - `scripts/test-views.cjs`：心跳區塊、升級提示。
  - 契約測試（`GOWORK=off`）。
  - 時間相關測試用相對時間（專案慣例）。
- **範圍**：
  - 在內：上述。
  - 不在內：可調門檻、晨報排程。

## Risks / Trade-offs

- [AI 提醒太囉嗦] → prompt 要求一則簡短提醒；有上限與防重複。
- [不受信任的聊天名稱進入主對話] → 先清理再截 30 字，不放摘要。
- [時段外累積太多，隔天一則塞滿] → 一則裡最多列 10 件，其餘寫「還有 n 件」。
