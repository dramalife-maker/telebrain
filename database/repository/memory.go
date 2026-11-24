package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/memory"

	"gorm.io/gorm"
)

// MemoryRepository stores the memories table.
type MemoryRepository struct {
	db *gorm.DB
}

var _ memory.Repository = (*MemoryRepository)(nil)

// NewMemoryRepository creates the repository.
func NewMemoryRepository(db *gorm.DB) *MemoryRepository { return &MemoryRepository{db: db} }

type memoryRow struct {
	ID              int64
	Content         string
	ChatID          *string
	MessageThreadID *string
}

func (row memoryRow) toMemory() memory.Memory {
	return memory.Memory{ID: row.ID, Content: row.Content, Scope: memory.Scope{ChatID: row.ChatID, ThreadID: row.MessageThreadID}}
}

const memoryColumns = "SELECT id, content, chat_id, message_thread_id FROM memories "

// Insert implements memory.Repository.
func (repository *MemoryRepository) Insert(ctx context.Context, content string, scope memory.Scope, at time.Time) (int64, error) {
	stamp := models.Time{Time: at}
	scope = scope.Normalize()
	var id int64
	err := repository.db.WithContext(ctx).Raw(
		"INSERT INTO memories (content, chat_id, message_thread_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?) RETURNING id",
		content, scope.ChatID, scope.ThreadID, stamp, stamp,
	).Scan(&id).Error
	if err != nil {
		return 0, fmt.Errorf("insert memory: %w", err)
	}
	return id, nil
}

// Count implements memory.Repository.
func (repository *MemoryRepository) Count(ctx context.Context, scope memory.Scope) (int64, error) {
	scope = scope.Normalize()
	var count int64
	query := "SELECT COUNT(*) FROM memories WHERE chat_id IS NULL"
	arguments := []any{}
	if scope.ChatID != nil {
		query = "SELECT COUNT(*) FROM memories WHERE chat_id = ? AND message_thread_id IS ?"
		arguments = []any{*scope.ChatID, scope.ThreadID}
	}
	if err := repository.db.WithContext(ctx).Raw(query, arguments...).Scan(&count).Error; err != nil {
		return 0, fmt.Errorf("count memories: %w", err)
	}
	return count, nil
}

// Get implements memory.Repository.
func (repository *MemoryRepository) Get(ctx context.Context, id int64) (memory.Memory, error) {
	var rows []memoryRow
	if err := repository.db.WithContext(ctx).Raw(memoryColumns+"WHERE id = ?", id).Scan(&rows).Error; err != nil {
		return memory.Memory{}, fmt.Errorf("read memory: %w", err)
	}
	if len(rows) == 0 {
		return memory.Memory{}, memory.ErrNotFound
	}
	return rows[0].toMemory(), nil
}

// UpdateContent implements memory.Repository.
func (repository *MemoryRepository) UpdateContent(ctx context.Context, id int64, content string, at time.Time) error {
	result := repository.db.WithContext(ctx).Exec("UPDATE memories SET content = ?, updated_at = ? WHERE id = ?", content, models.Time{Time: at}, id)
	if result.Error != nil {
		return fmt.Errorf("update memory: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return memory.ErrNotFound
	}
	return nil
}

// Delete implements memory.Repository.
func (repository *MemoryRepository) Delete(ctx context.Context, id int64) (bool, error) {
	result := repository.db.WithContext(ctx).Exec("DELETE FROM memories WHERE id = ?", id)
	if result.Error != nil {
		return false, fmt.Errorf("delete memory: %w", result.Error)
	}
	return result.RowsAffected > 0, nil
}

// ListVisible implements memory.Repository.
func (repository *MemoryRepository) ListVisible(ctx context.Context, scope memory.Scope) ([]memory.Memory, error) {
	scope = scope.Normalize()
	query := memoryColumns + "WHERE chat_id IS NULL ORDER BY id"
	arguments := []any{}
	if scope.ChatID != nil {
		query = memoryColumns + "WHERE chat_id IS NULL OR (chat_id = ? AND message_thread_id IS ?) ORDER BY id"
		arguments = []any{*scope.ChatID, scope.ThreadID}
	}
	return repository.list(ctx, query, arguments...)
}

// ListAll implements memory.Repository.
func (repository *MemoryRepository) ListAll(ctx context.Context) ([]memory.Memory, error) {
	return repository.list(ctx, memoryColumns+"ORDER BY id")
}

func (repository *MemoryRepository) list(ctx context.Context, query string, arguments ...any) ([]memory.Memory, error) {
	var rows []memoryRow
	if err := repository.db.WithContext(ctx).Raw(query, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list memories: %w", err)
	}
	memories := make([]memory.Memory, 0, len(rows))
	for _, row := range rows {
		memories = append(memories, row.toMemory())
	}
	return memories, nil
}
