# Go 版收件匣資料庫設計（DBA 審查 2026-11-22）

> 歷史文件：Go 版收件匣資料庫的移植設計；文中的「Rust 位置」指已移除的 Rust 實作，僅供追溯。

收件匣搬到 Go 時的資料表、migration、並發與冪等規則。各份 Go 收件匣規格的 tasks 直接引用本文件的段落。新 migration 版號以 `rdbms make` 產生，下文以 M-A、M-B 代稱。

## 1. 規格拆分與順序

| 順序 | 規格 | 內容 | Migration |
|---|---|---|---|
| 1 | `go-inbox-capture` | JSONL append／讀取／prune、去重、per-path 鎖、tmp+rename、檔尾換行檢查、測試 feed | 無 |
| 2 | `go-inbox-candidates` | 候選 upsert、digest、add／dismiss／restore 認領、digest watermark、保留清理、收件匣 API | M-A |
| 3 | `go-inbox-todo-destination` | mytodo sink（含去重）；待辦目的地設定與 mcp_agent sink 已移除 | 無 |
| 4 | `go-inbox-advice` | 批次建立與所有權、分析／送達認領、reeval、expire／prune、`accept_advice` | M-B |
| 5 | `go-inbox-advice-thread` | 討論訊息寫入、回覆目標解析 | 無（索引在 M-B） |

依賴：2 依賴 1；4 依賴 2 與 3；5 依賴 4。Go 使用從 Rust 複製出來的資料庫，與 Rust 不共用檔案，因此不需要 Rust、Go 並存期。

## 2. 通用規則

- 交易內不可呼叫 Telegram、agent、sink 或任何外部服務（`_txlock=immediate` 會持有寫入鎖，其他寫入者最多等 5 秒）；交易內只用交易 handle，不從池中另開連線。
- 條件式 UPDATE 用 `db.Exec` 或 `Model().Where().Updates(map)` 並檢查 `RowsAffected`；不用 `Save` 或 struct `Updates`（零值會被跳過）。upsert 用 `clause.OnConflict`。在 `db.Transaction` 內發現 `RowsAffected≠1` 要回傳 sentinel error 才會 rollback。
- 時間一律由 Go 注入、以 `models.Time` 格式化，直接以字串比較，不包 `datetime()`；DB 預設值只當後備。
- 表達式條件（例如 `ifnull(home_thread_id,0)=@thread`）必須與索引表達式完全一致，用 `Raw`／`Exec` 撰寫。
- 「已送出 Telegram 但寫入結果前 crash」維持至少一次語意（`last_error='attempt reserved; outcome unconfirmed'`），不假裝 exactly-once。

## 3. 擷取（go-inbox-capture）

- 收件匣狀態以 DB 為唯一真相；JSONL 只存原始訊息，不再寫 status（Rust 的 `mark_status`／`clear_status` 不搬）。
- 保留期清理改為「寫 `*.tmp` → `f.Sync()` → `os.Rename`」，與 append 共用 per-path `sync.Mutex`；Windows 上 rename 已開啟的檔案會失敗，append 必須用完即關，不長期持有 handle。
- `processed_retention_days` 原本靠 JSONL 內的 status，Go 改為 prune 時查 DB 已處理集合：`SELECT chat_id, thread_key, message_id FROM inbox_candidates WHERE status IN ('captured','dismissed')`（M-A 之前此表為舊 schema，查詢需相容）。
- append 前檢查檔尾是否為 `\n`；crash 留下半行時不可接在後面；讀取端遇到壞行跳過。

## 4. 候選（go-inbox-candidates，M-A）

### 4.1 認領與狀態

```go
// 認領：RowsAffected==0 時重讀；status!=pending → AlreadyProcessed，否則 → Processing(409)
db.Exec(`UPDATE inbox_candidates SET claimed_at=@now, updated_at=@now
  WHERE id=@id AND status='pending' AND (claimed_at IS NULL OR claimed_at < @leaseCutoff)`)
// sink.Add(...) 在交易外
// 完成：以 claimed_at 當 token
db.Exec(`UPDATE inbox_candidates SET status='captured', todo_ref=@ref, claimed_at=NULL, updated_at=@now
  WHERE id=@id AND status='pending' AND claimed_at=@token`)
// 失敗：SET claimed_at=NULL WHERE id=@id AND status='pending' AND claimed_at=@token
// dismiss：SET status='dismissed' WHERE id=@id AND status='pending' AND (claimed_at IS NULL OR claimed_at < @leaseCutoff)
// restore：SET status='pending' WHERE id=@id AND status='dismissed'
```

- 租約 5 分鐘（大於 sink 60 秒 timeout）；不新增 status 值，API 的 `pending/captured/dismissed` 不變。
- DB 寫入錯誤不可吞掉（Rust 的 `let _ = set_candidate_status_*` 不照搬）。

### 4.2 digest 寫入順序

1. 單一交易內 upsert 全部候選，並推進 watermark（`inbox_digest_state`）。
2. commit 後才送 Telegram 確認清單。
3. 送失敗時候選已在主控台可見，不重送。

```go
tx.Clauses(clause.OnConflict{
  Columns:   []clause.Column{{Name:"chat_id"},{Name:"thread_key"},{Name:"message_id"}},
  DoUpdates: clause.AssignmentColumns([]string{"label","chat_title","thread_title","message_date","text","updated_at"}),
}).Create(&rows) // 不更新 status、todo_ref、claimed_at、created_at
```

- `last_digest_end.utc` 檔由應用層在第一次啟動時匯入一次（UTC 無時區轉 `+08:00`），不放進 migration。
- digest 每次順便刪除 `captured/dismissed` 且 `updated_at` 早於 `summary_retention_days` 的候選。

### 4.3 M-A schema

`inbox_candidates` 沒有被參照，可用 `rebuildTable`。`{TW}` 為 `+08:00` 時間格式 GLOB，`{nowTaiwan}` 為台灣時間預設值（沿用 `1795285444` 的常數）。

```sql
CREATE TABLE inbox_candidates (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  chat_id      INTEGER NOT NULL,
  thread_key   TEXT    NOT NULL DEFAULT '' CHECK (thread_key NOT GLOB '*[^0-9]*'),
  message_id   INTEGER NOT NULL,
  label        TEXT    NOT NULL,
  chat_title   TEXT,
  thread_title TEXT,
  message_date TEXT    CHECK (message_date IS NULL OR message_date GLOB {TW}),
  text         TEXT    NOT NULL DEFAULT '' CHECK (length(text) <= 500),
  status       TEXT    NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','captured','dismissed')),
  todo_ref     TEXT    CHECK (todo_ref IS NULL OR (status = 'captured' AND trim(todo_ref) != '')),
  claimed_at   TEXT    CHECK (claimed_at IS NULL OR (status = 'pending' AND claimed_at GLOB {TW})),
  created_at   TEXT    NOT NULL DEFAULT {nowTaiwan} CHECK (created_at GLOB {TW}),
  updated_at   TEXT    NOT NULL DEFAULT {nowTaiwan} CHECK (updated_at GLOB {TW}),
  UNIQUE (chat_id, thread_key, message_id)
);
CREATE INDEX idx_inbox_candidates_pending   ON inbox_candidates (created_at DESC, id DESC) WHERE status = 'pending';
CREATE INDEX idx_inbox_candidates_processed ON inbox_candidates (updated_at) WHERE status IN ('captured','dismissed');

CREATE TABLE inbox_digest_state (
  id       INTEGER PRIMARY KEY CHECK (id = 1),
  last_end TEXT CHECK (last_end IS NULL OR last_end GLOB {TW})
);
```

搬資料：`thread_key`=`ifnull(thread_key,'')`；`chat_title`／`thread_title` 空白轉 NULL；`message_date` 轉台灣時間（`strftime` 接受 `T` 與 `Z`，轉不出來為 NULL）；`text`=`substr(text,1,500)`；`todo_ref`=`CASE WHEN status='captured' THEN NULLIF(trim(todo_ref),'') END`；`claimed_at`=NULL；`created_at`／`updated_at` 轉台灣時間，無法轉換時用 now。前置檢查：`thread_key GLOB '*[^0-9]*'` 的列，列出 id 後中止。`captured` 但 `todo_ref` 為 NULL 的舊列保留。

## 5. 待辦目的地（go-inbox-todo-destination）

- mytodo sink 去重：在 `todos` 先查 `source_type='inbox_candidate'` 且 source 相同的列，有就回傳既有 id（實作前先確認 `source` JSON 形狀）。
- 待辦目的地設定已移除（`remove-inbox-todo-destination`，migration `1795687700` 刪除 `app_settings` 的五個 `inbox_todo_*` 欄位）：確認加入的待辦一律寫 mytodo，要同步到外部工具用待辦同步連結器。原本的 mcp_agent sink、token 遮罩與過濾、切換目的地清 token 都隨之刪除。
- `VACUUM INTO` 備份檔含明文機密：備份檔權限只限本人、限制保留份數（列入 DB 待辦）。
## 6. 主動建議（go-inbox-advice，M-B）

### 6.1 條件式狀態寫入

| Rust 位置 | 問題 | Go 寫法 |
|---|---|---|
| `advice_store.rs:285-313`（skip／success） | 只有 `WHERE id=?`，過期後被寫回 `ready` | `AND status='pending_analysis'`；`RowsAffected=0` 丟棄結果 |
| `:316-345`、`:1100-1140`（失敗） | 先 SELECT 次數再無條件 UPDATE | 單一 UPDATE（見下） |
| `:1228-1243`（expire） | 無狀態條件 | `AND status IN ('pending_analysis','ready')` |
| `:1417-1459`（dismiss／restore） | 先讀再寫 | 守衛放進 UPDATE，加 CHECK |
| `:347-364`（送達成功） | 被 expire 搶先後狀態不一致 | `status IN ('ready','expired')` |

```sql
UPDATE inbox_advice_batches
SET status = CASE WHEN analysis_attempts >= @max THEN 'failed' ELSE 'pending_analysis' END,
    last_error = @err, updated_at = @now
WHERE id = @id AND status = 'pending_analysis';

UPDATE inbox_advice_batches
SET status = 'expired', updated_at = @now,
    last_error = CASE WHEN created_at < @cutoff THEN 'created over 24 hours ago without delivery'
                      WHEN home_chat_id != @home OR ifnull(home_thread_id,-1) != ifnull(@thread,-1) THEN 'home destination changed'
                      ELSE 'source chat removed from whitelist' END
WHERE status IN ('pending_analysis','ready')
  AND (created_at < @cutoff OR home_chat_id != @home OR ifnull(home_thread_id,-1) != ifnull(@thread,-1)
       OR source_chat_id NOT IN (SELECT chat_id FROM inbox_whitelist));
```

- reeval 失敗（`:548-590`、`:894-951`）改單一 UPDATE，`CASE WHEN reeval_attempts>=3 THEN ... END`。
- `reserve_*_attempt` 的租約做法正確，沿用；`RETRY_DELAY_SECONDS=600` 必須大於任何外部呼叫 timeout。
- `create_batch` 改 `INSERT ... ON CONFLICT DO NOTHING`，PK `(source_chat_id, source_thread_key, source_message_id)` 即所有權鎖；`claim_triggering_inbounds` 的 `INSERT OR IGNORE` 維持。
- `accept_advice`：`AlreadyProcessed` 時讀候選的 `todo_ref` 再試 `set_advice_todo_ref`，成功回 `AlreadyAdded`。

### 6.2 M-B schema

```sql
CREATE TABLE inbox_advice_batches (
  id                     INTEGER PRIMARY KEY AUTOINCREMENT,
  source_chat_id         INTEGER NOT NULL,
  source_thread_key      TEXT    NOT NULL DEFAULT '' CHECK (source_thread_key NOT GLOB '*[^0-9]*'),
  source_chat_title      TEXT,
  source_thread_title    TEXT,
  input_snapshot         TEXT    NOT NULL,
  result_json            TEXT    CHECK (result_json IS NULL OR json_valid(result_json)),
  status                 TEXT    NOT NULL DEFAULT 'pending_analysis'
                         CHECK (status IN ('pending_analysis','ignored','ready','sent','failed','expired')),
  analysis_attempts      INTEGER NOT NULL DEFAULT 0 CHECK (analysis_attempts >= 0),
  delivery_attempts      INTEGER NOT NULL DEFAULT 0 CHECK (delivery_attempts >= 0),
  next_attempt_at        TEXT    NOT NULL DEFAULT {nowTaiwan} CHECK (next_attempt_at GLOB {TW}),
  last_error             TEXT,
  home_chat_id           INTEGER NOT NULL,
  home_thread_id         INTEGER,
  sent_message_id        INTEGER,
  sent_at                TEXT    CHECK (sent_at IS NULL OR sent_at GLOB {TW}),
  dismissed_at           TEXT    CHECK (dismissed_at IS NULL OR dismissed_at GLOB {TW}),
  resolved_at            TEXT    CHECK (resolved_at IS NULL OR resolved_at GLOB {TW}),
  -- migration 1796450000：誰結案的，和 resolved_at 成對；reeval＝重新評估，todo＝連到的待辦完成或取消
  resolved_by            TEXT    CHECK (resolved_by IS NULL OR resolved_by IN ('reeval','todo')),
  reeval_watermark       INTEGER,
  reeval_attempts        INTEGER NOT NULL DEFAULT 0 CHECK (reeval_attempts BETWEEN 0 AND 3),
  reeval_next_attempt_at TEXT    CHECK (reeval_next_attempt_at IS NULL OR reeval_next_attempt_at GLOB {TW}),
  proposal_json          TEXT    CHECK (proposal_json IS NULL OR json_valid(proposal_json)),
  answers_json           TEXT    CHECK (answers_json  IS NULL OR json_valid(answers_json)),
  todo_ref               TEXT    CHECK (todo_ref IS NULL OR trim(todo_ref) != ''),
  created_at             TEXT    NOT NULL DEFAULT {nowTaiwan} CHECK (created_at GLOB {TW}),
  updated_at             TEXT    NOT NULL DEFAULT {nowTaiwan} CHECK (updated_at GLOB {TW}),
  CHECK (status != 'ready' OR result_json IS NOT NULL),
  CHECK (status != 'sent'  OR (sent_at IS NOT NULL AND sent_message_id IS NOT NULL)),
  CHECK (dismissed_at IS NULL OR resolved_at IS NULL)
);
CREATE INDEX idx_inbox_advice_due ON inbox_advice_batches (next_attempt_at, created_at)
  WHERE status IN ('pending_analysis','ready');
CREATE INDEX idx_inbox_advice_open ON inbox_advice_batches (source_chat_id, source_thread_key, sent_at DESC, id DESC)
  WHERE status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL;
CREATE UNIQUE INDEX ux_inbox_advice_delivery ON inbox_advice_batches (home_chat_id, ifnull(home_thread_id,0), sent_message_id)
  WHERE status = 'sent';

CREATE TABLE inbox_advice_inputs (
  batch_id          INTEGER NOT NULL REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
  source_chat_id    INTEGER NOT NULL,
  source_thread_key TEXT    NOT NULL DEFAULT '' CHECK (source_thread_key NOT GLOB '*[^0-9]*'),
  source_message_id INTEGER NOT NULL,
  created_at        TEXT    NOT NULL DEFAULT {nowTaiwan} CHECK (created_at GLOB {TW}),
  PRIMARY KEY (source_chat_id, source_thread_key, source_message_id)
);
CREATE INDEX idx_inbox_advice_inputs_batch ON inbox_advice_inputs (batch_id, source_message_id);

CREATE TABLE inbox_advice_messages (
  id                  INTEGER PRIMARY KEY AUTOINCREMENT,
  advice_id           INTEGER NOT NULL REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
  role                TEXT    NOT NULL CHECK (role IN ('user','brain')),
  text                TEXT    NOT NULL,
  via                 TEXT    NOT NULL CHECK (via IN ('telegram','console')),
  chat_id             INTEGER NOT NULL,
  thread_id           INTEGER,
  telegram_message_id INTEGER,
  created_at          TEXT    NOT NULL DEFAULT {nowTaiwan} CHECK (created_at GLOB {TW})
);
CREATE INDEX idx_inbox_advice_messages_thread ON inbox_advice_messages (advice_id, id);
CREATE UNIQUE INDEX ux_inbox_advice_messages_tg ON inbox_advice_messages (chat_id, telegram_message_id)
  WHERE telegram_message_id IS NOT NULL;
```

### 6.3 M-B 前置轉換（舊表上就地執行，順序固定）

1. 三張表的時間欄位轉 `+08:00`（batches：`created_at`、`updated_at`、`next_attempt_at`、`sent_at`、`dismissed_at`、`resolved_at`、`reeval_next_attempt_at`；inputs、messages 的 `created_at`）。
2. 仍不符格式的值：`created_at`／`updated_at` 改 now；`next_attempt_at` 改 `'1970-01-01 08:00:00+08:00'`（立即到期）；其餘改 NULL。
3. 狀態修正：

```sql
UPDATE inbox_advice_batches SET status='expired', last_error='migrated: missing or invalid result_json'
 WHERE status='ready' AND NOT ifnull(json_valid(NULLIF(trim(result_json),'')),0);
UPDATE inbox_advice_batches SET status='expired', last_error='migrated: sent without message id or time'
 WHERE status='sent' AND (sent_message_id IS NULL OR sent_at IS NULL);
UPDATE inbox_advice_batches SET dismissed_at = NULL WHERE resolved_at IS NOT NULL;
```

4. 空白與非法值：

```sql
UPDATE inbox_advice_batches SET
  result_json   = CASE WHEN json_valid(NULLIF(trim(result_json),''))   THEN result_json END,
  proposal_json = CASE WHEN json_valid(NULLIF(trim(proposal_json),'')) THEN proposal_json END,
  answers_json  = CASE WHEN json_valid(NULLIF(trim(answers_json),''))  THEN answers_json END,
  todo_ref = NULLIF(trim(todo_ref),''),
  source_thread_key = ifnull(source_thread_key,''),
  analysis_attempts = max(analysis_attempts,0), delivery_attempts = max(delivery_attempts,0),
  reeval_attempts = min(max(reeval_attempts,0),3);
```

5. 討論訊息去重（保留最小 id）：

```sql
DELETE FROM inbox_advice_messages WHERE telegram_message_id IS NOT NULL
  AND id NOT IN (SELECT min(id) FROM inbox_advice_messages WHERE telegram_message_id IS NOT NULL
                 GROUP BY chat_id, telegram_message_id);
```

前置檢查（列出後中止）：batches 與 inputs 的 `source_thread_key` 有非數字；同一 `(home_chat_id, ifnull(home_thread_id,0), sent_message_id)` 有多筆 `status='sent'`。孤兒：inputs 的 `batch_id`、messages 的 `advice_id` 不在 batches 時丟棄。

### 6.4 M-B 執行順序（交易內，沿用 rebuild helper）

1. `sqlite_master.sql` 含 `dismissed_at IS NULL OR resolved_at IS NULL` 時略過（可重跑）。
2. 前置檢查。
3. 6.3 的就地轉換。
4. 讀 `sequenceOf(db, "inbox_advice_messages")`。
5. 暫存子表（過濾孤兒）後 DROP 子表：

```sql
CREATE TABLE inbox_advice_inputs_stash AS
  SELECT * FROM inbox_advice_inputs   WHERE batch_id  IN (SELECT id FROM inbox_advice_batches);
CREATE TABLE inbox_advice_messages_stash AS
  SELECT * FROM inbox_advice_messages WHERE advice_id IN (SELECT id FROM inbox_advice_batches);
DROP TABLE inbox_advice_inputs;
DROP TABLE inbox_advice_messages;
```

6. `rebuildTable(batches)`（父表已無人參照）。
7. 建立新的 inputs、messages，從 stash 複製，DROP stash，建索引；messages 呼叫 `keepSequence(db, "inbox_advice_messages", seq)`。
8. 三張表各跑 `checkForeignKeys`。

M-B 的 `DependsOn` 設為 M-A。兩者都要驗證：Rust 格式的舊資料轉換後能經 Go models 讀回、第二次執行為 no-op、`PRAGMA foreign_key_check` 無輸出。

## 7. 建議討論（go-inbox-advice-thread）

- 討論訊息以 `(chat_id, telegram_message_id)` 唯一，寫入用 `ON CONFLICT DO NOTHING`；查詢改 `WHERE chat_id=? AND telegram_message_id=?`；回覆目標解析不需要 `thread_id` 條件。

## 8. 建議代發紀錄（advice-send）

migration `1796520000` 新增 `inbox_advice_outbound`，每次代發（成功或失敗）一列；`schema.sql` 不改。

```sql
CREATE TABLE inbox_advice_outbound (
  id                  INTEGER PRIMARY KEY AUTOINCREMENT,
  advice_id           INTEGER REFERENCES inbox_advice_batches(id) ON DELETE SET NULL,
  origin              TEXT    NOT NULL CHECK (origin IN ('manual','auto')),
  origin_kind         TEXT    NOT NULL CHECK (origin_kind IN ('draft','question')),
  text                TEXT    NOT NULL CHECK (length(text) BETWEEN 1 AND 4096),
  chat_id             INTEGER NOT NULL,
  thread_key          TEXT    NOT NULL DEFAULT '',
  reply_to_message_id INTEGER,
  telegram_message_id INTEGER,
  status              TEXT    NOT NULL CHECK (status IN ('pending','sent','failed','rejected')),
  error               TEXT,
  idempotency_key     TEXT,
  created_at          TEXT    NOT NULL CHECK (length(created_at)=25 AND created_at LIKE '____-__-__ __:__:__+08:00'),
  CHECK (status <> 'sent' OR telegram_message_id IS NOT NULL)
);
CREATE INDEX idx_inbox_advice_outbound_advice ON inbox_advice_outbound (advice_id, id);
CREATE INDEX idx_inbox_advice_outbound_rate   ON inbox_advice_outbound (origin, status, created_at);
CREATE INDEX idx_inbox_advice_outbound_chat   ON inbox_advice_outbound (chat_id, telegram_message_id);
CREATE UNIQUE INDEX idx_inbox_advice_outbound_idem ON inbox_advice_outbound (idempotency_key) WHERE idempotency_key IS NOT NULL;
```

- `created_at` 由程式以 `stamp(now)` 寫入（`+08:00`），沒有 DEFAULT；字串比較等於時間比較。
- `advice_id` 用 `ON DELETE SET NULL`：建議被保留期清掉後，紀錄仍留作限流計數與稽核。
- 本變更只寫 `origin='manual'` 與 `pending`／`sent`／`failed`；`auto`、`rejected` 留給自動詢問。
- 先寫 `pending` 再送：成功改 `sent` 並填 `telegram_message_id`，失敗改 `failed`；啟動時超過 5 分鐘仍是 `pending` 的改 `failed`（`error = stale_pending`）。
- `error` 只放錯誤代碼（`flood_wait_120`、`peer_flood`、`not_connected`、`send_failed`），不放訊息內容。
- 同一個 `idempotency_key` 只能有一列；重複請求回第一次的結果。

## 9. 自動詢問的欄位（advice-auto-ask）

migration `1796540000` 只加欄位（`ensureColumns`，重跑無變化）：

- `inbox_whitelist.allow_auto_ask INTEGER NOT NULL DEFAULT 0 CHECK (allow_auto_ask IN (0, 1))`：該聊天是否允許自動詢問。
- `inbox_advice_batches.auto_ask_fingerprint TEXT`：最近一次自動詢問嘗試時的 `ContentFingerprint`；等於目前內容的指紋就不再嘗試。
- `inbox_advice_batches.owner_acted_at TEXT`（`+08:00`，可為空）：擁有者最近一次改種類、採用或保留提議的時間，只由 `SetKind`、`AdoptDraft`、`ClearProposal` 寫入；其他擁有者介入各有自己的資料列（討論的 user 訊息、`origin='manual'` 的 outbound、`todo_ref`、`memories.source_advice_id`）。
- `inbox_advice_batches.track_next_remind_at TEXT`（`+08:00`，可為空）：kind 為 `track` 的開放建議下一次提醒的時間；不是追蹤或已結束的建議為 NULL。轉成追蹤時設定（有 `due_date` 為期限隔天 09:00，否則 `tracking.since` + 48 小時），每次提醒送出、再等或催送出後設為當下 + 48 小時，切換成別的類型、加入待辦、略過或結案時清空；還原仍是追蹤的建議時設為當下 + 48 小時。

每張卡片的自動送出次數與各項上限都從 `inbox_advice_outbound`（`origin='auto' AND status='sent'`，走 `(origin, status, created_at)` 索引）算，不另存。`origin='auto'` 的 `rejected` 列存重寫結果與原因代碼（`digits`、`chars`、`numerals`、`question_mark`、`length`、`newline`、`rewrite_failed`、`paused`）。