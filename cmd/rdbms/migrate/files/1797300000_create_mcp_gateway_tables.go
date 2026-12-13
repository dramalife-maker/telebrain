package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1797300000 of the tables of the external MCP gateway
type Migrate1797300000 struct {
}

// GetDescription of Migrate
func (*Migrate1797300000) GetDescription() string {
	return "外部 MCP 入口：client、工具與記憶標籤白名單、呼叫紀錄與冪等紀錄"
}

const mcpGatewayTables = `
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
`

// Up creates the tables that are not there yet; a new database has them from schema.sql.
func (*Migrate1797300000) Up(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(mcpGatewayTables).Error; err != nil {
			return fmt.Errorf("create the tables of the external MCP gateway: %w", err)
		}
		return nil
	})
}
