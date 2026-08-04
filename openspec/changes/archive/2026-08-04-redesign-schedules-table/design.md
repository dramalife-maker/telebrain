## Context

`schedules` 表目前的欄位（`todo_id, trigger_type, trigger_spec, timezone, action_type, action_payload, next_run_at, enabled`）把「觸發時間規格」與「執行內容」都塞進泛用的 `trigger_spec`/`action_payload` 欄位，且排程觸發後一律經由 `runs` 表建立一筆執行紀錄（`source='schedule'`），沿用跟 chat 觸發相同的機制（`interactive=0`、可 resume 的 session、落庫的 output/error）。這個機制原本是為了讓 chat 觸發的長任務有 audit trail，但排程觸發用不到「使用者可能在線上回答權限徵詢」（`interactive` 恆為 0）也用不到「使用者接著在同一個 topic 追問、需要 resume session」的能力，卻繼承了整套欄位與落庫邏輯。

使用者決定重新設計整張表，改用具名欄位取代 JSON blob，並讓排程觸發完全繞過 `runs`，改成無狀態執行、結果一律直接發 Telegram（成功或失敗皆然），不再依賴資料庫留存執行歷史。表結構採 drop & recreate，不做漸進式 migration（使用者已確認接受現有排程資料清空重建）。

## Goals / Non-Goals

**Goals:**

- `schedules` 表欄位語意具名、無 JSON blob，`kind`（`static`/`agent`）決定觸發後怎麼處理 `prompt`
- 排程觸發（無論成功失敗）直接透過 Telegram 通知，不落庫存執行歷史
- 排程觸發的 agent 任務無狀態：不接續 session，不需要 `runs`/`resume_session_id`
- 排程的回報目的地（`chat_id`/`message_thread_id`）固定在排程本身，建立時就決定
- `agent_type`/`agent_model` 讓排程可以指定要用哪個 catalog agent、可選覆蓋 model
- `sphere`（`personal`/`work`）與 `project_id` 提供分類與執行範圍

**Non-Goals:**

- 不做漸進式 schema migration（不保留舊資料、不寫欄位對應轉換腳本）
- 不支援排程「暫停」狀態（只有 active/done，停用 = 取消或刪除）
- 不支援排程觸發的 agent 任務接續 session 或人工介入權限徵詢
- 不支援排程各自指定時區（全域固定 `Asia/Taipei`）
- 不重新設計 `runs` 表本身的欄位（僅移除 `source='schedule'` 這條使用路徑）
- 不處理 `todo_id` 相關功能的替代方案（功能直接移除，不設計替代機制）

## Decisions

### 拿掉排程觸發的 runs 記錄，改為無狀態執行 + 直接通知

排程觸發原本经 `runs` 落庫（`status/output/error/pid/exit_code` 等），但使用者實際只透過 Telegram 看結果，資料庫裡的執行歷史從未被查閱過，反而讓失敗有可能靜默留在 DB 裡沒人發現。改成：`scheduler.py` 觸發時直接呼叫執行邏輯（`static` 直接發送 `prompt`；`agent` 呼叫 agent catalog 執行），成功結果與例外都直接透過 Telegram Bot API 發送到該筆排程的 `chat_id`/`message_thread_id`，不建立任何 `runs` 記錄。

`runs` 表結構保留給 chat 觸發使用；`runs.schedule_id` 欄位與 `source='schedule'` 這個 CHECK 分支移除（`source` CHECK 收斂為只允許 `'chat'`，或視情況直接移除 `source` 欄位——留給 tasks 階段依實際 chat 觸發是否仍需要這個欄位決定）。

替代方案考慮過「保留 runs 但只存最新一筆（覆寫而非累積歷史）」，但這仍然是「資料庫裡有使用者看不到的狀態」，沒有解決真正的問題（失敗要主動通知，而非留給使用者自己查），故不採用。

### kind 欄位取代 action_type，prompt 取代 action_payload

`kind IN ('static', 'agent')`：`static` 對應原本 `action_type='notify'`，觸發時把 `prompt` 內容原封不動發送；`agent` 對應原本 `action_type='agent'`，觸發時把 `prompt` 當指令丟給 `agent_type` 指定的 catalog agent 執行，執行結果再發送。原本 `action_payload`（JSON）拆成具名的 `title`（顯示用名稱，不參與執行邏輯）與 `prompt`（實際發送內容或 agent 指令），不再需要 JSON 解析。

### cron 欄位身兼 recurring 與 once 兩種語意，靠 is_recurring 判斷怎麼解讀

`is_recurring=true` 時 `cron` 存 cron 運算式；`is_recurring=false` 時 `cron` 欄位借用來存 once 觸發的本地時間 ISO 字串（例如 `2026-08-10 09:00`），沿用 `schedules.py::_parse_once` 既有邏輯——無 tzinfo 的字串視為排程宣告時區（全域 `Asia/Taipei`）。這個決策是為了少一個欄位，代價是欄位名稱與 once 情境下的實際內容不一致，`schedules.py` 的 `next_after()` 需要先看 `is_recurring` 才能決定怎麼 parse `cron` 欄位值。

### agent_type 對應 catalog key，而非 AgentConfig.profile

`config.py` 的 `agents: dict[str, AgentConfig]` 用名稱當 key，每個 entry 各自帶 `command/args/model/effort/profile`。若 `agent_type` 只存 `profile`（`claude-code`/`cursor`/`kiro`），執行時無法決定要呼叫哪個 `command`（同一個 profile 可能有多個 catalog entry，`command` 路徑不同）。因此 `agent_type` 存的是 catalog key 本身，執行時查 `config.agents[agent_type]` 取得 `command/args/profile`；`agent_model`（排程表自己的欄位）若非 NULL 則覆蓋該 catalog entry 的 `model`，NULL 則吃 catalog 預設值。

`agent_type` 不做 DB 層 FK（catalog 存在設定檔，不是表），有效性檢查放在建立排程時的應用層驗證（MCP tool handler / `store.py` 寫入前檢查 `agent_type` 是否存在於當前載入的 `config.agents`）。

### 排程觸發的 agent 執行固定套用 bypass permission args

排程觸發時沒有使用者在線上可以回答權限徵詢（等同現有 `runs.interactive=0` 的既有語意），因此執行時固定套用既有 permission-bypass-mode 機制產生的 args，不询问、不等待。這與現有 bypass 機制的「workers-only」範圍一致，非新增授權路徑。

### status 兩態（active/done），無 pause

`enabled` boolean 換成 `status TEXT CHECK (status IN ('active', 'done'))`。`done` 是終態：cron 排程僅能由使用者主動取消進入 `done`（無自動失敗轉態，例如連續執行失敗不會讓排程自動變成 done）；once 排程觸發完畢後（無論成功失敗）自動轉為 `done`，取代現有「靠 `next_run_at IS NULL` 猜測排程是否已完成」的模糊語意（原本 `next_run_at IS NULL` 可能代表新建失敗、once 已過期、或其他原因，三種情況無法區分）。不支援「暫停後恢復」——要停用排程就是取消（進入 done）或直接刪除該筆。

### sphere 為固定 enum，project_id 為 nullable FK

`sphere CHECK (sphere IN ('personal', 'work'))`：先用固定枚舉而非自由文字，避免同義詞打散（例如「工作」跟「work」變成兩種分類），未來若需要更多分類再擴充 CHECK。`project_id INTEGER REFERENCES projects(id) ON DELETE SET NULL`：語意對應現有 `runs.project_id`（agent 執行時的工作目錄與權限範圍）。`kind=static` 時 `project_id` 必須為 NULL——這個互斥關係只在應用層（MCP tool handler 建立/更新排程時）驗證，不用 CHECK constraint 強制（因為 SQLite CHECK 對「依賴另一欄位值的條件必填」表達較繁瑣，且錯誤訊息對使用者不友善）。

## Implementation Contract

**資料結構（`src/telebrain/db/schema.sql`）：**

```sql
CREATE TABLE schedules (
    id                INTEGER PRIMARY KEY,
    title             TEXT    NOT NULL,
    kind              TEXT    NOT NULL CHECK (kind IN ('static', 'agent')),
    prompt            TEXT    NOT NULL,
    cron              TEXT    NOT NULL,
    is_recurring      INTEGER NOT NULL,
    next_run          TEXT,
    status            TEXT    NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'done')),
    chat_id           TEXT    NOT NULL,
    message_thread_id TEXT,
    sphere            TEXT    NOT NULL CHECK (sphere IN ('personal', 'work')),
    project_id        INTEGER REFERENCES projects(id) ON DELETE SET NULL,
    agent_type        TEXT,
    agent_model       TEXT,
    created_at        TEXT    NOT NULL DEFAULT (datetime('now'))
);
```

`kind='agent'` 時 `agent_type` 為必填（應用層驗證，非 DB CHECK，因為互斥條件跨欄位）；`kind='static'` 時 `agent_type`/`agent_model`/`project_id` 皆須為 NULL（應用層驗證）。

**行為契約：**

- `schedules.py::next_after()` 簽章改為吃 `is_recurring: bool, cron: str, after: datetime | None`（拿掉 `trigger_type`/`timezone` 參數），內部固定使用全域時區常數（預設 `Asia/Taipei`，可由 config 覆蓋，沿用既有 `SchedulerConfig` 或新增等效設定）。回傳值語意不變：UTC 字串，或 `None` 代表 once 已過期。
- `scheduler.py` 輪詢邏輯改讀 `next_run`（原 `next_run_at`）與 `status='active'`（原 `enabled=1`）。觸發時：
  - `kind='static'`：直接把 `prompt` 發送到 `chat_id`/`message_thread_id`
  - `kind='agent'`：查 `config.agents[agent_type]` 取得 command/args/profile，套用 bypass permission args，若 `agent_model` 非 NULL 則覆蓋 model，執行後把結果（或例外訊息）發送到 `chat_id`/`message_thread_id`
  - 執行過程拋出的例外必須捕捉並轉成 Telegram 通知（訊息需清楚標示是哪個排程失敗），不得讓例外只留在 log 裡靜默結束
  - 觸發後：`is_recurring=true` 呼叫 `next_after()` 更新 `next_run`；`is_recurring=false` 觸發後將 `status` 更新為 `'done'`（無論執行成功或失敗都算「已觸發過」，故轉態與執行結果無關，只跟 once 是否已經到點觸發過有關）
- `runs` 表不再接受 `source='schedule'` 寫入；`mcp/tools.py`、`brain.py`、`executor.py` 裡處理排程觸發分支時，一律不建立 `runs` 記錄，也不透過 `runs` 追蹤排程觸發狀態

**驗收條件：**

- `tests/test_schedules.py`：涵蓋新版 `next_after()` 簽章（recurring cron 推算下一次時間、once 未到點回傳時間字串、once 已過期回傳 `None`）
- `tests/test_scheduler.py`：涵蓋輪詢讀新欄位（`next_run`/`status`）、`static`/`agent` 兩種 `kind` 觸發後不建立 `runs` 記錄、once 觸發後 `status` 轉為 `done`、agent 執行例外時發送失敗通知而非靜默
- `tests/test_mcp_tools.py`：涵蓋建立排程 MCP tool 對新欄位的驗證（`kind=static` 時 `project_id`/`agent_type`/`agent_model` 必須為 NULL；`kind=agent` 時 `agent_type` 必須存在於當前 config 的 `agents` catalog）

**範圍邊界：**

- 範圍內：`schedules` 表結構、`schedules.py`/`scheduler.py`/`mcp/tools.py` 中處理排程建立與觸發的邏輯、`store.py`/`userdata.py` 的 CRUD、`runs` 表移除 schedule 觸發路徑、對應測試與文件更新
- 範圍外：`runs` 表本身欄位重新設計（僅移除不再使用的分支/欄位，不做其他調整）、`todos` 表結構調整、chat 觸發流程的任何行為變更、Telegram 通知的訊息格式細節設計（沿用現有發送訊息的既有機制/介面）

## Risks / Trade-offs

- [Risk] 排程觸發失敗且 Telegram 發送也失敗（例如 bot API 暫時不可用），此時錯誤會真的完全遺失，因為不再有資料庫落地。→ Mitigation：至少寫一行 log（現有 logging 機制），作為最後防線；不在此變更範圍內加裝額外的失敗重試或告警機制。
- [Risk] `cron` 欄位身兼兩種語意（cron 運算式 / once ISO 字串）依賴 `is_recurring` 才能正確解讀，未來若有人忘記檢查 `is_recurring` 直接把 `cron` 當 cron 運算式解析，會在 once 排程上炸掉。→ Mitigation：`schedules.py::next_after()` 是唯一應該解讀這個欄位的地方，其他程式碼一律透過這個函式取得下一次觸發時間，不直接讀 `cron` 欄位判斷邏輯。
- [Risk] 全域固定時區（拿掉每筆排程可指定時區）如果使用者未來需要處理跨時區排程（例如提醒不同時區的人），需要重新加回欄位並補 migration。→ Mitigation：已知取捨，使用者已確認接受，目前使用情境是單一使用者、單一時區。
- [Risk] Drop & recreate 會清空現有 `schedules` 表所有資料（若已有正式環境資料）。→ Mitigation：使用者已確認接受資料清空；`tasks.md` 需包含明確步驟提醒操作者這是破壞性 migration，執行前需自行決定是否需要手動備份。

## Migration Plan

1. 更新 `src/telebrain/db/schema.sql`：`DROP TABLE IF EXISTS schedules`，以新結構 `CREATE TABLE schedules`；`runs` 表移除 `source='schedule'` CHECK 分支（或整個 `source` 欄位，視 chat 觸發是否仍需要區分來源而定，於 tasks 階段依程式碼實際依賴決定）
2. 部署時机：SQLite 檔案於下次啟動時執行 schema.sql 會直接砍掉重建 `schedules` 表，等同清空所有既有排程資料——需要在部署前提醒操作者（README 或 release note 註記）
3. 無回滾腳本：若需要回滾，需手動還原舊版 `schema.sql` 並還原資料庫檔案備份（若有）

## Open Questions

- `runs` 表的 `source` 欄位是完全移除，還是收斂 CHECK 只允許 `'chat'`（保留欄位但收斂值域）？取決於 tasks 階段檢視 `runs` 相關程式碼（`brain.py`/`executor.py`）對 `source` 欄位的實際依賴程度。
- `runs.schedule_id` FK 欄位是否還有其他用途（例如 chat 觸發時記錄「這是哪個排程手動觸發的」）？若沒有殘留用途則一併移除。
