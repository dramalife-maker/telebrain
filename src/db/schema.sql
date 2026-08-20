-- telebrain schema
--
-- 兩個 writer（D15）：MCP server 寫 todos / schedules / projects，
-- telebrain 寫 sessions / audit_log 與 schedules.next_run。所以要 WAL。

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
    created_at        TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_schedules_due
    ON schedules (next_run) WHERE status = 'active';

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
