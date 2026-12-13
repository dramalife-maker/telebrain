package migrate

import (
	"io"
	"strings"
	"testing"
)

// mcpGatewayTablesVersion is the migration that creates the tables of the external MCP gateway.
const mcpGatewayTablesVersion = 1797300000

// Feature: 外部 MCP 入口的資料表
//
//	Scenario: 前一版資料庫升級後有五張表與限制，重跑不出錯（external-mcp-gateway: Clients are managed from the command line）
//	  Given 前一版的資料庫
//	  When 遷移兩次
//	  Then 五張表可寫入合法列；bearer 沒有 token、雜湊不是 64 碼小寫 hex、enabled 為 2、outcome 不在清單都被拒
func Test_Migrate_MCPGatewayTables_CreatedWithTheirChecks(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(mcpGatewayTablesVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}

	err := runVersions(ctx, db, io.Discard, versionsThrough(mcpGatewayTablesVersion))
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(mcpGatewayTablesVersion))

	if err != nil || againErr != nil {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	hash := strings.Repeat("a", 64)
	at := "'2026-12-12 10:00:00+08:00'"
	execAll(ctx, t, db,
		`INSERT INTO mcp_clients (name, token_sha256, token_hint, created_at) VALUES ('claude', '`+hash+`', 'abc123', `+at+`)`,
		`INSERT INTO mcp_client_tools (client_id, tool_name) VALUES (1, 'memory_list')`,
		`INSERT INTO mcp_client_memory_tags (client_id, tag) VALUES (1, '共享')`,
		`INSERT INTO mcp_client_calls (client_id, tool_name, outcome, duration_ms, called_at) VALUES (1, 'memory_list', 'ok', 3, `+at+`)`,
		`INSERT INTO mcp_client_idempotency (client_id, idempotency_key, request_sha256, todo_id, created_at) VALUES (1, 'k1', 'h', 7, `+at+`)`,
	)
	for name, statement := range map[string]string{
		"bearer without a token": `INSERT INTO mcp_clients (name, created_at) VALUES ('a', ` + at + `)`,
		"short hash":             `INSERT INTO mcp_clients (name, token_sha256, created_at) VALUES ('b', 'abc', ` + at + `)`,
		"upper case hash":        `INSERT INTO mcp_clients (name, token_sha256, created_at) VALUES ('c', '` + strings.Repeat("A", 64) + `', ` + at + `)`,
		"blank name":             `INSERT INTO mcp_clients (name, token_sha256, created_at) VALUES (' ', '` + strings.Repeat("b", 64) + `', ` + at + `)`,
		"enabled 2":              `UPDATE mcp_clients SET enabled = 2`,
		"enabled with a mark":    `UPDATE mcp_clients SET lockdown_at = ` + at,
		"unknown outcome":        `INSERT INTO mcp_client_calls (client_id, tool_name, outcome, duration_ms, called_at) VALUES (1, 'x', 'maybe', 1, ` + at + `)`,
		"padded tag":             `INSERT INTO mcp_client_memory_tags (client_id, tag) VALUES (1, ' x ')`,
		"call of no client":      `INSERT INTO mcp_client_calls (client_id, tool_name, outcome, duration_ms, called_at) VALUES (99, 'x', 'ok', 1, ` + at + `)`,
		"delete with calls":      `DELETE FROM mcp_clients WHERE id = 1`,
	} {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
