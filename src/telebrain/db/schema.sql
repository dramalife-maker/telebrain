-- telebrain schema
--
-- 兩個 writer（D15）：MCP server 寫 todos / schedules / projects，
-- telebrain 寫 runs / messages 與 schedules.next_run。所以要 WAL。
--
-- schedules 為 drop & recreate：既有排程列會清空。

PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;

CREATE TABLE IF NOT EXISTS todos (
    id          INTEGER PRIMARY KEY,
    content     TEXT    NOT NULL,
    status      TEXT    NOT NULL DEFAULT 'open'
                CHECK (status IN ('open', 'done', 'cancelled')),
    due_at      TEXT,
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

-- DROP 期間暫時關閉 FK：既有 runs.schedule_id 仍參考舊表。
PRAGMA foreign_keys = OFF;
DROP TABLE IF EXISTS schedules;

CREATE TABLE schedules (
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
    created_at        TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_schedules_due
    ON schedules (next_run) WHERE status = 'active';

PRAGMA foreign_keys = ON;

-- chat 觸發才建 run；排程觸發不落庫。
CREATE TABLE IF NOT EXISTS runs (
    id                INTEGER PRIMARY KEY,
    source            TEXT    NOT NULL CHECK (source IN ('chat')),
    schedule_id       INTEGER REFERENCES schedules(id) ON DELETE SET NULL,
    project_id        INTEGER REFERENCES projects(id) ON DELETE SET NULL,

    -- 結果要回到哪裡（D22：一個長任務一個 topic）
    origin_chat_id    TEXT    NOT NULL,
    message_thread_id TEXT,
    status_message_id TEXT,

    -- 有沒有人在線上可以回答權限徵詢。
    interactive       INTEGER NOT NULL DEFAULT 1,

    action_type       TEXT    NOT NULL,
    -- 這筆 run 要做什麼，例如 {"task": "修 login bug"}。跟 output 分開存。
    payload           TEXT    NOT NULL DEFAULT '{}',
    status            TEXT    NOT NULL DEFAULT 'pending'
                      CHECK (status IN ('pending', 'running', 'ok', 'failed',
                                        'cancelled', 'interrupted', 'waiting_input')),
    agent             TEXT,
    acp_session_id    TEXT,
    -- 使用者在任務 topic 裡接著問時，要接回哪一條 agent session。
    resume_session_id TEXT,
    pid               INTEGER,
    exit_code         INTEGER,
    total_tokens      INTEGER,
    output            TEXT,
    error             TEXT,
    started_at        TEXT,
    finished_at       TEXT,
    created_at        TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_runs_active
    ON runs (status) WHERE status IN ('pending', 'running', 'waiting_input');

-- 對話記憶按 thread 分（D6）：開新 topic 就是開新 session。
CREATE TABLE IF NOT EXISTS messages (
    id         INTEGER PRIMARY KEY,
    thread_id  TEXT,
    role       TEXT    NOT NULL CHECK (role IN ('user', 'assistant', 'tool')),
    content    TEXT    NOT NULL,
    tool_calls TEXT,
    created_at TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_messages_thread ON messages (thread_id, id);
