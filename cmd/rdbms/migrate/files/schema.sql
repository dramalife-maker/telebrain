-- telebrain schema
--
-- 兩個 writer（D15）：MCP server 寫 todos / schedules / projects，
-- telebrain 寫 sessions / audit_log 與 schedules.next_run。所以要 WAL。

CREATE TABLE IF NOT EXISTS todos (
    id          INTEGER PRIMARY KEY,
    title       TEXT    NOT NULL DEFAULT '',
    content     TEXT    NOT NULL,
    status      TEXT    NOT NULL DEFAULT 'open'
                CHECK (status IN ('open', 'doing', 'done', 'cancelled')),
    due_at      TEXT,
    start_at    TEXT,
    type_id     INTEGER,
    completed_at TEXT,
    source_type TEXT,
    source      TEXT,
    params      TEXT,
    created_at  TEXT    NOT NULL DEFAULT (datetime('now')),
    updated_at  TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- 待辦類型清單（設定頁管理）；名稱唯一，依 sort_order、id 排序。
CREATE TABLE IF NOT EXISTS todo_types (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT    NOT NULL UNIQUE,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    ai_instruction TEXT    NOT NULL DEFAULT '',
    connector_id INTEGER
);

-- 外部待辦同步的連接器。token 只存在這裡，API 不回傳。
CREATE TABLE IF NOT EXISTS todo_connectors (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL UNIQUE,
    enabled      INTEGER NOT NULL DEFAULT 1,
    url          TEXT    NOT NULL,
    token        TEXT    NOT NULL DEFAULT '',
    create_tool  TEXT    NOT NULL,
    create_args  TEXT    NOT NULL,
    id_path      TEXT    NOT NULL,
    update_tool  TEXT,
    update_args  TEXT,
    status_map   TEXT    NOT NULL,
    params       TEXT    NOT NULL DEFAULT '[]'
);

-- 沒有類型的待辦用哪一個連接器，以及同步間隔（小時，1–24，預設 3）。
CREATE TABLE IF NOT EXISTS todo_sync_settings (
    id                    INTEGER PRIMARY KEY CHECK (id = 1),
    interval_hours        INTEGER NOT NULL DEFAULT 3,
    default_connector_id  INTEGER
);

-- 待辦在某個連接器上的對照。同一待辦最多一筆 active = 1。
CREATE TABLE IF NOT EXISTS todo_sync_links (
    todo_id      INTEGER NOT NULL,
    connector_id INTEGER NOT NULL,
    external_id  TEXT,
    args_hash    TEXT    NOT NULL DEFAULT '',
    last_push_at TEXT,
    active       INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT,
    PRIMARY KEY (todo_id, connector_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS todo_sync_links_one_active
    ON todo_sync_links (todo_id) WHERE active = 1;

-- 每個連接器最近一輪的結果。時間是 UTC，格式 YYYY-MM-DD HH:MM:SS。
CREATE TABLE IF NOT EXISTS todo_sync_runs (
    connector_id INTEGER PRIMARY KEY,
    started_at   TEXT,
    ended_at     TEXT,
    successes    INTEGER NOT NULL DEFAULT 0,
    failures     INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT
);

-- 明確長期記憶（偏好／約束／約定）；非逐則聊天紀錄。
-- chat_id IS NULL = 全域；有值時與 message_thread_id 成對綁定 thread。
CREATE TABLE IF NOT EXISTS memories (
    id          INTEGER PRIMARY KEY,
    content     TEXT    NOT NULL,
    chat_id     TEXT,
    message_thread_id TEXT,
    created_at  TEXT    NOT NULL DEFAULT (datetime('now')),
    updated_at  TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- 定位與授權同一張表（D11）。writable 同時決定能不能改檔和能不能跑 shell。
CREATE TABLE IF NOT EXISTS projects (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL UNIQUE,
    path        TEXT    NOT NULL,
    aliases     TEXT    NOT NULL DEFAULT '[]',
    writable    INTEGER NOT NULL DEFAULT 0,
    description TEXT    NOT NULL DEFAULT '',
    enabled     INTEGER NOT NULL DEFAULT 1,
    system_prompt TEXT,
    created_at  TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- 大腦提議註冊專案，等使用者在聊天軟體上確認。
-- 沒有 writable 欄位：提議一律註冊成唯讀，放開權限只能從指令列做。
CREATE TABLE IF NOT EXISTS project_proposals (
    id          INTEGER PRIMARY KEY,
    name        TEXT    NOT NULL,
    path        TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    reason      TEXT    NOT NULL DEFAULT '',
    status      TEXT    NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending', 'approved', 'rejected', 'expired')),
    created_at  TEXT    NOT NULL DEFAULT (datetime('now')),
    decided_at  TEXT
);

CREATE INDEX IF NOT EXISTS idx_proposals_pending
    ON project_proposals (id) WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS schedules (
    id                INTEGER PRIMARY KEY,
    title             TEXT    NOT NULL,
    kind              TEXT    NOT NULL CHECK (kind IN ('static', 'agent')),
    prompt            TEXT    NOT NULL,
    cron              TEXT    NOT NULL,
    is_recurring      INTEGER NOT NULL,
    -- 唯一由 telebrain 直接改的欄位之一，UTC。
    next_run          TEXT,
    status            TEXT    NOT NULL DEFAULT 'active'
                      CHECK (status IN ('active', 'done')),
    chat_id           TEXT    NOT NULL,
    message_thread_id TEXT,
    sphere            TEXT    NOT NULL CHECK (sphere IN ('personal', 'work')),
    project_id        INTEGER REFERENCES projects(id) ON DELETE SET NULL,
    agent_type        TEXT,
    agent_model       TEXT,
    template_id       INTEGER,
    -- UTC；非 NULL 表示暫停（status 仍為 active）。
    paused_at         TEXT,
    -- 最近一次觸發或手動執行：UTC 時間、ok／failed／skipped、失敗摘要。
    last_run_at       TEXT,
    last_result       TEXT,
    last_error        TEXT,
    created_at        TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_schedules_due
    ON schedules (next_run) WHERE status = 'active';

-- Telegram document 下載歷程；清理只標記 deleted，不刪 row。
CREATE TABLE IF NOT EXISTS doc_downloads (
    id             INTEGER PRIMARY KEY,
    chat_id        TEXT    NOT NULL,
    thread_id      TEXT,
    message_id     TEXT    NOT NULL,
    file_name      TEXT    NOT NULL,
    absolute_path  TEXT    NOT NULL,
    tg_file_id     TEXT    NOT NULL,
    downloaded_at  TEXT    NOT NULL DEFAULT (datetime('now')),
    deleted        INTEGER NOT NULL DEFAULT 0,
    deleted_at     TEXT
);

CREATE INDEX IF NOT EXISTS idx_doc_downloads_pending
    ON doc_downloads (downloaded_at) WHERE deleted = 0;

-- 非阻塞 MCP 交辦後的延遲追蹤；與 schedules 完全分離。
CREATE TABLE IF NOT EXISTS followups (
    id                  INTEGER PRIMARY KEY,
    title               TEXT    NOT NULL,
    prompt              TEXT    NOT NULL,
    chat_id             TEXT    NOT NULL,
    message_thread_id   TEXT,
    agent_type          TEXT    NOT NULL,
    agent_model         TEXT,
    project_id          INTEGER REFERENCES projects(id) ON DELETE SET NULL,
    next_run            TEXT    NOT NULL,
    interval_seconds    INTEGER NOT NULL DEFAULT 300,
    attempt_count       INTEGER NOT NULL DEFAULT 0,
    status              TEXT    NOT NULL DEFAULT 'active'
                        CHECK (status IN ('active', 'done', 'abandoned')),
    result_summary      TEXT,
    brain_notified      INTEGER NOT NULL DEFAULT 0,
    created_at          TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_followups_due
    ON followups (next_run) WHERE status = 'active';

CREATE INDEX IF NOT EXISTS idx_followups_pending_notify
    ON followups (id) WHERE status = 'done' AND brain_notified = 0;

PRAGMA foreign_keys = ON;

-- 每個 (chat_id, thread_id) 一條持續 session；thread_id NULL = 一般對話。
-- SQLite 對 PRIMARY KEY 中的 NULL 不強制唯一，一般對話唯一性由應用層 upsert 保證。
CREATE TABLE IF NOT EXISTS sessions (
    chat_id        TEXT    NOT NULL,
    thread_id      TEXT,
    acp_session_id TEXT    NOT NULL,
    agent          TEXT    NOT NULL,
    project_id     INTEGER REFERENCES projects(id) ON DELETE SET NULL,
    system_prompt  TEXT,
    summary        TEXT,
    updated_at     TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (chat_id, thread_id)
);

-- profile 模型清單快取；seed = 程式內建，cli = CLI 刷新取得。
CREATE TABLE IF NOT EXISTS agent_models (
    profile     TEXT NOT NULL,
    model_id    TEXT NOT NULL,
    label       TEXT NOT NULL DEFAULT '',
    source      TEXT NOT NULL CHECK (source IN ('seed', 'cli')),
    fetched_at  TEXT NOT NULL DEFAULT (datetime('now')),
    enabled     INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (profile, model_id)
);

-- 越權嘗試與排程器錯誤的稽核紀錄。
CREATE TABLE IF NOT EXISTS audit_log (
    id         INTEGER PRIMARY KEY,
    content    TEXT    NOT NULL,
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

-- 設定、機密與狀態旗標：一個 key 一列。key 是設定 API 的路徑名（小寫，例如 chat.token），狀態旗標以 state. 開頭；
-- value 是 JSON；沒有列的 key 讀成預設值。
CREATE TABLE IF NOT EXISTS app_settings (
    key        TEXT PRIMARY KEY CHECK (key = lower(key) AND length(key) > 0),
    value      TEXT NOT NULL CHECK (json_valid(value)),
    updated_at TEXT NOT NULL
);

-- Inbox 白名單；kind 為 dm／group。空＝該 kind 不監聽。
-- label 為顯示用名稱；不參與收訊比對。
CREATE TABLE IF NOT EXISTS inbox_whitelist (
    chat_id INTEGER PRIMARY KEY,
    kind    TEXT    NOT NULL CHECK (kind IN ('dm', 'group')),
    label   TEXT
);

-- 允許互動的 chat；user_ids_json／thread_ids_json 為 JSON 陣列字串。
-- thread_ids_json 為 NULL 表示不限制 topic；陣列中的 JSON null 代表 General。
CREATE TABLE IF NOT EXISTS chat_allowed (
    chat_id         INTEGER PRIMARY KEY,
    user_ids_json   TEXT    NOT NULL,
    require_mention INTEGER NOT NULL DEFAULT 0,
    thread_ids_json TEXT,
    label           TEXT,
    kind            TEXT    NOT NULL DEFAULT 'trusted' CHECK (kind IN ('trusted','coworker')),
    memory_tags_json TEXT   CHECK (memory_tags_json IS NULL OR (json_valid(memory_tags_json) AND json_type(memory_tags_json)='array' AND json_array_length(memory_tags_json) <= 10))
);

-- AI Provider：一種工具怎麼啟動。command 空白代表用 kind 預設指令；args_json 為 NULL 代表用 kind 預設 args，
-- JSON 陣列（含空陣列）代表明確指定的 args；env_json 的值是秘密。同一 kind id 最小的那筆是它的預設 Provider。
CREATE TABLE IF NOT EXISTS providers (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    kind      TEXT    NOT NULL CHECK (kind IN ('claude-code', 'cursor', 'agy', 'codex')),
    name      TEXT    NOT NULL UNIQUE CHECK (length(trim(name)) > 0),
    command   TEXT    NOT NULL DEFAULT '',
    args_json TEXT    CHECK (args_json IS NULL OR (json_valid(args_json) AND json_type(args_json) = 'array')),
    env_json  TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(env_json) AND json_type(env_json) = 'object')
);

INSERT OR IGNORE INTO providers (id, kind, name) VALUES
    (1, 'claude-code', 'Claude Code'),
    (2, 'cursor', 'Cursor'),
    (3, 'agy', 'Antigravity'),
    (5, 'codex', 'Codex');

-- 可派工的 agent：名稱加上它使用的 AI Provider。idx_agents_provider_id 由 migration 建立。
CREATE TABLE IF NOT EXISTS agents (
    name        TEXT    PRIMARY KEY,
    provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
    model       TEXT,
    effort      TEXT,
    good_at     TEXT    NOT NULL DEFAULT '',
    enabled     INTEGER NOT NULL DEFAULT 1
);

-- Inbox 主動建議批次與送達狀態。
CREATE TABLE IF NOT EXISTS inbox_advice_batches (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    source_chat_id     INTEGER NOT NULL,
    source_thread_key  TEXT    NOT NULL DEFAULT '',
    source_chat_title   TEXT,
    source_thread_title TEXT,
    input_snapshot     TEXT    NOT NULL,
    result_json        TEXT,
    status             TEXT    NOT NULL DEFAULT 'pending_analysis'
                       CHECK (status IN ('pending_analysis', 'ignored', 'ready', 'sent', 'failed', 'expired')),
    analysis_attempts  INTEGER NOT NULL DEFAULT 0,
    delivery_attempts  INTEGER NOT NULL DEFAULT 0,
    next_attempt_at    TEXT    NOT NULL DEFAULT (datetime('now')),
    last_error         TEXT,
    home_chat_id       INTEGER NOT NULL,
    home_thread_id     INTEGER,
    sent_message_id    INTEGER,
    sent_at            TEXT,
    dismissed_at       TEXT,
    resolved_at        TEXT,
    reeval_watermark   INTEGER,
    reeval_attempts    INTEGER NOT NULL DEFAULT 0,
    reeval_next_attempt_at TEXT,
    proposal_json      TEXT,
    answers_json       TEXT,
    todo_ref           TEXT,
    created_at         TEXT    NOT NULL DEFAULT (datetime('now')),
    updated_at         TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_inbox_advice_batches_status
    ON inbox_advice_batches (status);

CREATE INDEX IF NOT EXISTS idx_inbox_advice_batches_delivery
    ON inbox_advice_batches (home_chat_id, home_thread_id, sent_message_id);

-- 批次選入的來源訊息；thread_key 為空字串代表無話題。
CREATE TABLE IF NOT EXISTS inbox_advice_inputs (
    batch_id           INTEGER NOT NULL REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
    source_chat_id     INTEGER NOT NULL,
    source_thread_key  TEXT    NOT NULL DEFAULT '',
    source_message_id  INTEGER NOT NULL,
    created_at         TEXT    NOT NULL DEFAULT (datetime('now')),
    PRIMARY KEY (source_chat_id, source_thread_key, source_message_id)
);

CREATE INDEX IF NOT EXISTS idx_inbox_advice_inputs_batch
    ON inbox_advice_inputs (batch_id);

-- 建議討論記錄；每一則屬於建議討論的使用者或大腦訊息。
CREATE TABLE IF NOT EXISTS inbox_advice_messages (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    advice_id           INTEGER NOT NULL REFERENCES inbox_advice_batches(id) ON DELETE CASCADE,
    role                TEXT    NOT NULL CHECK (role IN ('user', 'brain')),
    text                TEXT    NOT NULL,
    via                 TEXT    NOT NULL CHECK (via IN ('telegram', 'console')),
    chat_id             INTEGER NOT NULL,
    thread_id           INTEGER,
    telegram_message_id INTEGER,
    created_at          TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_inbox_advice_messages_delivery
    ON inbox_advice_messages (chat_id, thread_id, telegram_message_id);

CREATE INDEX IF NOT EXISTS idx_inbox_advice_messages_thread
    ON inbox_advice_messages (advice_id, id);

-- Inbox 摘要候選與處理狀態。
CREATE TABLE IF NOT EXISTS inbox_candidates (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    chat_id      INTEGER NOT NULL,
    thread_key   TEXT    NOT NULL DEFAULT '',
    message_id   INTEGER NOT NULL,
    label        TEXT    NOT NULL,
    chat_title   TEXT,
    thread_title TEXT,
    title        TEXT CHECK (title IS NULL OR (length(title) BETWEEN 1 AND 40 AND title = trim(title))),
    message_date TEXT,
    text         TEXT    NOT NULL DEFAULT '',
    status       TEXT    NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'captured', 'dismissed')),
    todo_ref     TEXT,
    created_at   TEXT    NOT NULL DEFAULT (datetime('now')),
    updated_at   TEXT    NOT NULL DEFAULT (datetime('now')),
    UNIQUE (chat_id, thread_key, message_id)
);

CREATE INDEX IF NOT EXISTS idx_inbox_candidates_status
    ON inbox_candidates (status, created_at);

-- 外部 MCP 入口。
CREATE TABLE IF NOT EXISTS mcp_clients (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  name         TEXT NOT NULL UNIQUE CHECK (length(trim(name)) > 0),
  auth_method  TEXT NOT NULL DEFAULT 'bearer' CHECK (auth_method IN ('bearer','oauth')),
  token_sha256 TEXT UNIQUE CHECK (token_sha256 IS NULL OR
                 (length(token_sha256) = 64 AND token_sha256 NOT GLOB '*[^0-9a-f]*')),
  token_hint   TEXT,
  enabled      INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0,1)),
  created_at   TEXT NOT NULL,
  last_used_at TEXT,
  lockdown_at  TEXT,
  CHECK (auth_method <> 'bearer' OR token_sha256 IS NOT NULL),
  CHECK (lockdown_at IS NULL OR enabled = 0)
);
CREATE TABLE IF NOT EXISTS mcp_client_tools (
  client_id INTEGER NOT NULL REFERENCES mcp_clients(id) ON DELETE CASCADE,
  tool_name TEXT    NOT NULL CHECK (length(tool_name) > 0),
  PRIMARY KEY (client_id, tool_name)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS mcp_client_memory_tags (
  client_id INTEGER NOT NULL REFERENCES mcp_clients(id) ON DELETE CASCADE,
  tag       TEXT    NOT NULL CHECK (length(tag) > 0 AND tag = trim(tag)),
  PRIMARY KEY (client_id, tag)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS mcp_client_calls (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  client_id   INTEGER NOT NULL REFERENCES mcp_clients(id) ON DELETE RESTRICT,
  tool_name   TEXT    NOT NULL CHECK (length(tool_name) > 0),
  outcome     TEXT    NOT NULL CHECK (outcome IN ('ok','tool_error','protocol_error','denied')),
  duration_ms INTEGER NOT NULL CHECK (duration_ms >= 0),
  called_at   TEXT    NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mcp_client_calls_called_at ON mcp_client_calls (called_at);
CREATE TABLE IF NOT EXISTS mcp_client_idempotency (
  client_id       INTEGER NOT NULL REFERENCES mcp_clients(id) ON DELETE RESTRICT,
  idempotency_key TEXT    NOT NULL CHECK (length(idempotency_key) BETWEEN 1 AND 128),
  request_sha256  TEXT    NOT NULL,
  todo_id         INTEGER NOT NULL,
  created_at      TEXT    NOT NULL,
  PRIMARY KEY (client_id, idempotency_key)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_mcp_client_idempotency_created_at ON mcp_client_idempotency (created_at);
