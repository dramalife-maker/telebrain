package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"telebrain/database/models"
	"telebrain/domain/mcpclient"
	"telebrain/domain/todo"

	"gorm.io/gorm"
)

// MCPClientRepository stores the clients of the external MCP gateway.
type MCPClientRepository struct {
	db *gorm.DB
}

var _ mcpclient.Repository = (*MCPClientRepository)(nil)

// NewMCPClientRepository creates the repository.
func NewMCPClientRepository(db *gorm.DB) *MCPClientRepository { return &MCPClientRepository{db: db} }

// Add implements mcpclient.Repository.
func (repository *MCPClientRepository) Add(ctx context.Context, client mcpclient.NewClient) (int64, error) {
	var id int64
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var taken int64
		if err := tx.Raw(`SELECT COUNT(*) FROM mcp_clients WHERE name = ?`, client.Name).Scan(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return mcpclient.ErrNameTaken
		}
		err := tx.Raw(`INSERT INTO mcp_clients (name, auth_method, token_sha256, token_hint, created_at) VALUES (?, ?, ?, ?, ?) RETURNING id`,
			client.Name, mcpclient.AuthBearer, client.TokenSHA256, client.TokenHint, models.Time{Time: client.CreatedAt}).Scan(&id).Error
		if err != nil {
			return err
		}
		if err := insertEach(tx, insertClientTool, id, client.Tools); err != nil {
			return err
		}
		return insertEach(tx, insertClientTag, id, client.Tags)
	})
	if errors.Is(err, mcpclient.ErrNameTaken) {
		return 0, err
	}
	if err != nil {
		return 0, fmt.Errorf("add the mcp client: %w", err)
	}
	return id, nil
}

const (
	insertClientTool = `INSERT INTO mcp_client_tools (client_id, tool_name) VALUES (?, ?)`
	insertClientTag  = `INSERT INTO mcp_client_memory_tags (client_id, tag) VALUES (?, ?)`
)

// insertEach runs statement for the client and each distinct value.
func insertEach(tx *gorm.DB, statement string, id int64, values []string) error {
	for _, value := range distinct(values) {
		if err := tx.Exec(statement, id, value).Error; err != nil {
			return err
		}
	}
	return nil
}

// distinct is the values trimmed, sorted and without blanks or repeats.
func distinct(values []string) []string {
	var cleaned []string
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			cleaned = append(cleaned, value)
		}
	}
	slices.Sort(cleaned)
	return slices.Compact(cleaned)
}

// mcpClientRow is a row of mcp_clients.
type mcpClientRow struct {
	ID         int64
	Name       string
	AuthMethod string
	TokenHint  *string
	Enabled    bool
	CreatedAt  models.Time
	LastUsedAt *models.Time
	LockdownAt *models.Time
}

const mcpClientColumns = `SELECT id, name, auth_method, token_hint, enabled, created_at, last_used_at, lockdown_at FROM mcp_clients`

// List implements mcpclient.Repository.
func (repository *MCPClientRepository) List(ctx context.Context) ([]mcpclient.Client, error) {
	db := repository.db.WithContext(ctx)
	var rows []mcpClientRow
	if err := db.Raw(mcpClientColumns + ` ORDER BY name`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list the mcp clients: %w", err)
	}
	clients := make([]mcpclient.Client, 0, len(rows))
	for _, row := range rows {
		client, err := clientOf(db, row)
		if err != nil {
			return nil, err
		}
		clients = append(clients, client)
	}
	return clients, nil
}

// clientOf is the client of a row with its tools and tags.
func clientOf(db *gorm.DB, row mcpClientRow) (mcpclient.Client, error) {
	client := mcpclient.Client{ID: row.ID, Name: row.Name, AuthMethod: row.AuthMethod, Enabled: row.Enabled, CreatedAt: row.CreatedAt.Time}
	if row.TokenHint != nil {
		client.TokenHint = *row.TokenHint
	}
	if row.LastUsedAt != nil {
		used := row.LastUsedAt.Time
		client.LastUsedAt = &used
	}
	if row.LockdownAt != nil {
		locked := row.LockdownAt.Time
		client.LockdownAt = &locked
	}
	if err := db.Raw(`SELECT tool_name FROM mcp_client_tools WHERE client_id = ? ORDER BY tool_name`, row.ID).Scan(&client.Tools).Error; err != nil {
		return mcpclient.Client{}, fmt.Errorf("read the tools of mcp client %d: %w", row.ID, err)
	}
	if err := db.Raw(`SELECT tag FROM mcp_client_memory_tags WHERE client_id = ? ORDER BY tag`, row.ID).Scan(&client.Tags).Error; err != nil {
		return mcpclient.Client{}, fmt.Errorf("read the tags of mcp client %d: %w", row.ID, err)
	}
	return client, nil
}

// CreateTodoOnce implements mcpclient.Repository. Every transaction begins with the write lock, so two writes of one key
// run one after the other; a key that is inserted in between all the same makes the transaction start over once.
func (repository *MCPClientRepository) CreateTodoOnce(ctx context.Context, clientID int64, key, requestHash string, draft todo.Draft) (int64, bool, error) {
	var (
		id      int64
		created bool
	)
	once := func() error {
		return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var stored struct {
				RequestSHA256 string `gorm:"column:request_sha256"`
				TodoID        int64
			}
			found := tx.Raw(`SELECT request_sha256, todo_id FROM mcp_client_idempotency WHERE client_id = ? AND idempotency_key = ?`, clientID, key).Scan(&stored)
			switch {
			case found.Error != nil:
				return found.Error
			case found.RowsAffected > 0 && stored.RequestSHA256 != requestHash:
				return mcpclient.ErrKeyReused
			case found.RowsAffected > 0:
				id, created = stored.TodoID, false
				return nil
			}
			inserted, err := insertTodo(tx, draft)
			if err != nil {
				return err
			}
			id, created = inserted, true
			return tx.Exec(`INSERT INTO mcp_client_idempotency (client_id, idempotency_key, request_sha256, todo_id, created_at) VALUES (?, ?, ?, ?, ?)`,
				clientID, key, requestHash, inserted, models.Time{Time: draft.At}).Error
		})
	}
	err := once()
	if err != nil && strings.Contains(err.Error(), uniqueViolationText) {
		err = once()
	}
	switch {
	case errors.Is(err, mcpclient.ErrKeyReused):
		return 0, false, err
	case err != nil:
		return 0, false, fmt.Errorf("create the todo of the mcp client: %w", err)
	}
	return id, created, nil
}

// FindByTokenHash implements mcpclient.Repository.
func (repository *MCPClientRepository) FindByTokenHash(ctx context.Context, hash string) (mcpclient.Client, bool, error) {
	db := repository.db.WithContext(ctx)
	var rows []mcpClientRow
	if err := db.Raw(mcpClientColumns+` WHERE token_sha256 = ?`, hash).Scan(&rows).Error; err != nil {
		return mcpclient.Client{}, false, fmt.Errorf("find the mcp client of a token: %w", err)
	}
	if len(rows) == 0 {
		return mcpclient.Client{}, false, nil
	}
	client, err := clientOf(db, rows[0])
	return client, err == nil, err
}

// Touch implements mcpclient.Repository.
func (repository *MCPClientRepository) Touch(ctx context.Context, id int64, at time.Time) error {
	if err := repository.db.WithContext(ctx).Exec(`UPDATE mcp_clients SET last_used_at = ? WHERE id = ?`, models.Time{Time: at}, id).Error; err != nil {
		return fmt.Errorf("record the use of mcp client %d: %w", id, err)
	}
	return nil
}

// RecordCall implements mcpclient.Repository.
func (repository *MCPClientRepository) RecordCall(ctx context.Context, call mcpclient.Call) error {
	err := repository.db.WithContext(ctx).Exec(`INSERT INTO mcp_client_calls (client_id, tool_name, outcome, duration_ms, called_at) VALUES (?, ?, ?, ?, ?)`,
		call.ClientID, call.Tool, call.Outcome, max(call.Duration.Milliseconds(), 0), models.Time{Time: call.At}).Error
	if err != nil {
		return fmt.Errorf("record a call of mcp client %d: %w", call.ClientID, err)
	}
	return nil
}

// Purge implements mcpclient.Repository.
func (repository *MCPClientRepository) Purge(ctx context.Context, callsBefore, keysBefore time.Time) error {
	db := repository.db.WithContext(ctx)
	if err := db.Exec(`DELETE FROM mcp_client_calls WHERE called_at < ?`, models.Time{Time: callsBefore}).Error; err != nil {
		return fmt.Errorf("purge the call records of the mcp clients: %w", err)
	}
	if err := db.Exec(`DELETE FROM mcp_client_idempotency WHERE created_at < ?`, models.Time{Time: keysBefore}).Error; err != nil {
		return fmt.Errorf("purge the idempotency records of the mcp clients: %w", err)
	}
	return nil
}

// Update implements mcpclient.Repository.
func (repository *MCPClientRepository) Update(ctx context.Context, id int64, change mcpclient.Change) error {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := mustExist(tx, id); err != nil {
			return err
		}
		if change.Enabled != nil {
			statement := `UPDATE mcp_clients SET enabled = 0 WHERE id = ?`
			if *change.Enabled {
				statement = `UPDATE mcp_clients SET enabled = 1, lockdown_at = NULL WHERE id = ?`
			}
			if err := tx.Exec(statement, id).Error; err != nil {
				return err
			}
		}
		if change.Tools != nil {
			if err := tx.Exec(`DELETE FROM mcp_client_tools WHERE client_id = ?`, id).Error; err != nil {
				return err
			}
			if err := insertEach(tx, insertClientTool, id, *change.Tools); err != nil {
				return err
			}
		}
		if change.Tags != nil {
			if err := tx.Exec(`DELETE FROM mcp_client_memory_tags WHERE client_id = ?`, id).Error; err != nil {
				return err
			}
			return insertEach(tx, insertClientTag, id, *change.Tags)
		}
		return nil
	})
	return wrapWrite("update the mcp client", err)
}

// Lockdown implements mcpclient.Repository.
func (repository *MCPClientRepository) Lockdown(ctx context.Context, at time.Time) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(`UPDATE mcp_clients SET enabled = 0, lockdown_at = ? WHERE enabled = 1`, models.Time{Time: at})
	return result.RowsAffected, wrapWrite("pause the mcp clients", result.Error)
}

// RestoreLockdown implements mcpclient.Repository.
func (repository *MCPClientRepository) RestoreLockdown(ctx context.Context) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(`UPDATE mcp_clients SET enabled = 1, lockdown_at = NULL WHERE lockdown_at IS NOT NULL`)
	return result.RowsAffected, wrapWrite("restore the mcp clients", result.Error)
}

// DismissLockdown implements mcpclient.Repository.
func (repository *MCPClientRepository) DismissLockdown(ctx context.Context) error {
	return wrapWrite("clear the lockdown marks", repository.db.WithContext(ctx).Exec(`UPDATE mcp_clients SET lockdown_at = NULL WHERE lockdown_at IS NOT NULL`).Error)
}

// Rotate implements mcpclient.Repository.
func (repository *MCPClientRepository) Rotate(ctx context.Context, id int64, tokenSHA256, tokenHint string) error {
	result := repository.db.WithContext(ctx).Exec(`UPDATE mcp_clients SET token_sha256 = ?, token_hint = ? WHERE id = ?`, tokenSHA256, tokenHint, id)
	if result.Error == nil && result.RowsAffected == 0 {
		return mcpclient.ErrNotFound
	}
	return wrapWrite("rotate the token of the mcp client", result.Error)
}

// Remove implements mcpclient.Repository.
func (repository *MCPClientRepository) Remove(ctx context.Context, id int64) error {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := mustExist(tx, id); err != nil {
			return err
		}
		// the records restrict the delete of their client; tools and tags cascade
		for _, statement := range []string{
			`DELETE FROM mcp_client_idempotency WHERE client_id = ?`,
			`DELETE FROM mcp_client_calls WHERE client_id = ?`,
			`DELETE FROM mcp_clients WHERE id = ?`,
		} {
			if err := tx.Exec(statement, id).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return wrapWrite("remove the mcp client", err)
}

// mustExist is mcpclient.ErrNotFound when there is no client of the id.
func mustExist(tx *gorm.DB, id int64) error {
	var found int64
	if err := tx.Raw(`SELECT COUNT(*) FROM mcp_clients WHERE id = ?`, id).Scan(&found).Error; err != nil {
		return err
	}
	if found == 0 {
		return mcpclient.ErrNotFound
	}
	return nil
}

// wrapWrite names the write that failed; nil and mcpclient.ErrNotFound stay as they are.
func wrapWrite(what string, err error) error {
	if err == nil || errors.Is(err, mcpclient.ErrNotFound) {
		return err
	}
	return fmt.Errorf("%s: %w", what, err)
}
