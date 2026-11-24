## Context

Go 版目前讀寫的 `sessions` 與 `agents` 兩張表沿用 Rust 的建表內容（`cmd/rdbms/migrate/files/schema.sql`）：

- `sessions`：主鍵 `(chat_id TEXT, thread_id TEXT)`，主聊天的 `thread_id` 為 NULL；SQLite 的主鍵允許多個 NULL，所以「一個聊天一筆主聊天紀錄」只靠應用層的 upsert 保證。`agent` 是 NOT NULL 文字，沒有外鍵；`acp_session_id` 是 NOT NULL。
- `agents`：主鍵 `name`，`profile` 是不受約束的文字。
- 儲存設定時，`SettingsRepository.Save` 在一個交易裡把 `agents` 整表刪除再重寫。
- 大腦（`services/brain`）開 conversation 時：讀紀錄，有紀錄就用記錄的 agent，沒有就用 `brain.agent`；有紀錄且非強制重開時先嘗試 resume，失敗就開新 session，開新 session 時注入摘要與記憶。
- 遷移執行器（`cmd/rdbms/migrate`）依相依順序執行 `Up(db)`，不包外層交易；既有的表重建（`todos`）在自己的交易裡「建新表、複製、刪舊表、改名」。連線已啟用 `foreign_keys`（`pkg/rdbms`）。
- 時間欄位已由遷移 `1795181515` 統一為台灣時間加 `+08:00`。
- 資料庫目前有 9 筆 session、5 筆 agent；session 的 `agent` 值皆存在於 `agents`。

## Goals / Non-Goals

**Goals:**

- `sessions` 的識別欄位用正確的型別，並由資料庫保證一個聊天只有一筆主聊天紀錄。
- session 與 agent 以外鍵連結，agent 被移除不會連帶刪除 session 與摘要。
- 儲存設定不再毀掉 session 的外鍵關係。
- 欄位命名與 agent 種類無關，為 codex 的 thread id 預留位置。
- API 輸出與契約測試不變。

**Non-Goals:**

- 不整理 `memories`、`agent_models` 與其他資料表。
- 不改 API 欄位名、前端與契約測試。
- 不新增 agent 種類或後端（見 `go-agent-registry`、`go-codex-headless`）。
- 不改 domain 層的 `ChatID`、`ThreadID` 為整數型別；整數只存在資料庫與儲存庫的邊界轉換。

## Decisions

### sessions 加 id 主鍵與唯一索引

`sessions` 改為 `id INTEGER PRIMARY KEY`，另建唯一索引 `(chat_id, ifnull(thread_id, 0))`。替代方案：`thread_id NOT NULL DEFAULT 0`（主聊天用 0）——放棄，因為會讓「0 代表主聊天」這個特殊值滲進程式；維持現狀只靠應用層——放棄，資料庫無法保證唯一。唯一索引的表達式用 `ifnull(thread_id, 0)`，因為 Telegram 的 thread id 不會是 0。

### 識別欄位在資料庫用 INTEGER，domain 維持文字

`chat_id`、`thread_id` 在資料庫是 INTEGER，`session.Record` 與 `session.Listing` 的 `ChatID`、`ThreadID` 維持字串，由 `SessionRepository` 以 `strconv` 轉換。替代方案：把 domain 與 brain、conversation 全改成 int64——放棄，影響面大而且 API 輸出本來就是字串，對本次目標沒有幫助。轉換失敗（不是十進位整數）回傳錯誤，不寫入。

### agent 欄位改為可為 NULL 的外鍵並設為 SET NULL

`sessions.agent` 改為可為 NULL，`REFERENCES agents(name) ON UPDATE CASCADE ON DELETE SET NULL`。替代方案：不加外鍵、程式端檢查——放棄，因為已決定由資料庫保證一致；`ON DELETE CASCADE`——放棄，會連摘要一起刪除。

### 儲存設定時 agents 改為差異更新

`SettingsRepository.Save` 對 `agents` 改為依名稱 upsert（`ON CONFLICT(name) DO UPDATE`），再刪除不在新設定中的名稱。原本的「全刪再重寫」在有外鍵後會使每次儲存都把所有 session 的 `agent` 設成 NULL。改名等同「刪除舊名稱、新增新名稱」，舊名稱的 session 會變成 NULL，這是預期行為。

### agent 為 NULL 時大腦用預設 agent 並跳過 resume

`services/brain` 在讀到 `Agent` 為 NULL 的紀錄時，用 `brain.agent` 解析 agent，不呼叫 `Resume`，直接 `Open` 並走既有的新 session 注入（摘要、記憶、briefing）。開完後以實際使用的 agent 名稱寫回紀錄。理由：`agent_session_id` 屬於原本的 agent，換 agent 後 resume 必定失敗。`session.Record.Agent` 改為 `*string`。

### 遷移拆成 agents 與 sessions 兩支，agents 先做

兩支遷移：`agents` 加 profile 的 CHECK 約束（SQLite 無法用 ALTER 加 CHECK，需重建）；`sessions` 重建成新形狀。必須先重建 `agents`、再重建 `sessions`：在 `sessions` 已經外鍵參照 `agents` 時刪除舊的 `agents` 表，會觸發 `ON DELETE SET NULL` 而清掉所有 session 的 agent。`sessions` 遷移相依於 `agents` 遷移與時間遷移 `1795181515`。每支都在自己的交易裡重建，並且可重複執行（已是新形狀就略過）。

### sessions 遷移的資料轉換規則

複製時：`chat_id`、`thread_id` 用 `CAST(... AS INTEGER)`，先檢查是否全為十進位整數，否則中止並指出該列，舊表保持不動；`agent` 不在 `agents` 的設為 NULL；`(chat_id, ifnull(thread_id,0))` 重複時保留 `updated_at` 最新的一列。

### agent session id 欄位改名

`acp_session_id` 改名為 `agent_session_id`（在重建 `sessions` 時一併完成），Go 結構欄位 `ACPSessionID` 改為 `AgentSessionID`，`controllers/session` 輸出時仍使用 JSON 鍵 `acp_session_id`。

## Implementation Contract

**Behavior**

- 一般使用者看不到變化：`GET /api/sessions` 的內容與格式不變，大腦的對話流程不變。
- agent 被移除後，該 agent 的 session 仍在，摘要仍在；下一則訊息由預設 agent 開新 session 並帶入摘要。
- 儲存設定不再清掉 session 與 agent 的連結。

**Interface / data shape**

- `sessions(id INTEGER PRIMARY KEY, chat_id INTEGER NOT NULL, thread_id INTEGER, agent_session_id TEXT NOT NULL, agent TEXT REFERENCES agents(name) ON UPDATE CASCADE ON DELETE SET NULL, project_id INTEGER REFERENCES projects(id) ON DELETE SET NULL, system_prompt TEXT, summary TEXT, updated_at TEXT NOT NULL)`，外加唯一索引 `(chat_id, ifnull(thread_id, 0))`。
- `agents.profile` 的 CHECK：`claude-code`、`cursor`、`codex`、`agy`、`kiro`。
- `session.Record{ChatID string, ThreadID *string, AgentSessionID string, Agent *string, ProjectID *int64, SystemPrompt *string, Summary *string}`；`session.Listing` 同樣以 `AgentSessionID`、`Agent *string` 表示。
- 新遷移編號接在 `1795181515` 之後（`agents` 一支、`sessions` 一支），登記於 `cmd/rdbms/migrate/version.go`。

**Failure modes**

- 儲存庫遇到不是十進位整數的 `chat_id`／`thread_id` 文字：回傳錯誤，不寫入。
- 遷移遇到非整數識別欄位：回傳錯誤並指出列，舊 `sessions` 表不變，遷移紀錄標為失敗（沿用執行器既有行為）。
- 寫入的 `agent` 不存在於 `agents`：外鍵錯誤，由呼叫端（大腦在寫入前已成功解析 agent）視為程式錯誤。

**Acceptance criteria**

- 規格 `go-session-storage` 的每個 scenario 都有對應的 Go 測試（遷移測試、儲存庫測試、設定儲存測試、大腦測試、controller 測試）。
- `make test`、`make linter`、`make wire` 全過；Go 契約測試連跑兩次全綠，契約測試檔案不修改。
- 在根目錄 `telebrain.db` 的暫存副本上跑遷移成功，9 筆 session 與 5 筆 agent 保留，所有 session 的 `agent` 仍指向原 agent。

**Scope boundaries**

- 在範圍內：`sessions`、`agents` 的 schema 與遷移，session 儲存庫，設定儲存的 agents 差異更新，大腦對 NULL agent 的處理，`AGENTS.md` 的相關說明。
- 不在範圍內：其他資料表、API 欄位名與前端、新 agent 或新後端、`agent_models`、domain 層識別欄位改為整數。

## Risks / Trade-offs

- [重建 `agents` 時外鍵誤觸發 SET NULL] → 兩支遷移的順序固定為 agents 先、sessions 後，並有測試以「`sessions` 已存在且參照 `agents`」的情況驗證不會清掉 agent。
- [遷移資料轉換遺漏] → 遷移測試覆蓋文字轉整數、不存在的 agent、重複主聊天列、非數字識別欄位、重複執行。
- [domain 與資料庫型別不一致] → 轉換集中在 `SessionRepository` 一處並有測試；domain 層不碰整數。
- [刪除 agent 後預設 agent 與原 agent 的行為不同] → 屬預期；摘要仍會注入，使用者可再把同名 agent 加回，但舊 `agent_session_id` 不會恢復。
- [`Record.Agent` 改為指標會牽動呼叫端] → 編譯期即會發現；`UpsertSession` 命令仍要求寫入時 `Agent` 非空。

## Migration Plan

1. 遷移 A：重建 `agents`，加入 `profile` 的 CHECK；已有該 CHECK 就略過。
2. 遷移 B：重建 `sessions`，依「sessions 遷移的資料轉換規則」複製，建立唯一索引；已是新形狀就略過。
3. 根目錄 `telebrain.db` 於 Go server 首次啟動或手動 `go run . rdbms migrate telebrain.db` 時套用；套用前先備份該檔。
4. 回滾：還原備份檔；程式碼回到上一個 commit。這份資料庫已與 Rust 分家，不需顧及 Rust 讀取。
