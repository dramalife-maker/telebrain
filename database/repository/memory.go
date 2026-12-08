package repository

import (
	"context"
	"fmt"
	"strings"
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
	Title           *string
	Tag             *string
	ExpiresAt       *string
	SourceAdviceID  *int64
	HabitChatID     *int64
}

func (row memoryRow) toMemory() memory.Memory {
	return memory.Memory{
		ID: row.ID, Content: row.Content, Scope: memory.Scope{ChatID: row.ChatID, ThreadID: row.MessageThreadID},
		Title: valueOrEmpty(row.Title), Tag: valueOrEmpty(row.Tag), ExpiresAt: valueOrEmpty(row.ExpiresAt), SourceAdviceID: row.SourceAdviceID,
		HabitChatID: row.HabitChatID,
	}
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// nullIfEmpty stores an absent field as NULL.
func nullIfEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

const memoryColumns = "SELECT id, content, chat_id, message_thread_id, title, tag, expires_at, source_advice_id, habit_chat_id FROM memories "

// activeMemory keeps the memories whose expiry day, bound as today, has not passed.
const activeMemory = "(expires_at IS NULL OR expires_at >= ?)"

// Insert implements memory.Repository.
func (repository *MemoryRepository) Insert(ctx context.Context, stored memory.Memory, at time.Time) (int64, error) {
	return insertMemory(repository.db.WithContext(ctx), stored, at)
}

// insertMemory is Insert on db, which may be a transaction.
func insertMemory(db *gorm.DB, stored memory.Memory, at time.Time) (int64, error) {
	stamp := models.Time{Time: at}
	scope := stored.Scope.Normalize()
	var id int64
	err := db.Raw(
		"INSERT INTO memories (content, chat_id, message_thread_id, title, tag, expires_at, source_advice_id, habit_chat_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id",
		stored.Content, scope.ChatID, scope.ThreadID, nullIfEmpty(stored.Title), nullIfEmpty(stored.Tag), nullIfEmpty(stored.ExpiresAt),
		stored.SourceAdviceID, stored.HabitChatID, stamp, stamp,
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

// UpdateFields implements memory.Repository.
func (repository *MemoryRepository) UpdateFields(ctx context.Context, id int64, changes memory.Changes, at time.Time) error {
	assignments, arguments := []string{"updated_at = ?"}, []any{models.Time{Time: at}}
	if changes.Content != nil {
		assignments, arguments = append(assignments, "content = ?"), append(arguments, *changes.Content)
	}
	for _, field := range []struct {
		column string
		value  *string
	}{{"title", changes.Title}, {"tag", changes.Tag}, {"expires_at", changes.ExpiresAt}} {
		if field.value != nil {
			assignments, arguments = append(assignments, field.column+" = ?"), append(arguments, nullIfEmpty(*field.value))
		}
	}
	if changes.ClearHabitChat || (changes.Tag != nil && *changes.Tag != memory.TagHabit) {
		assignments = append(assignments, "habit_chat_id = NULL")
	}
	result := repository.db.WithContext(ctx).Exec("UPDATE memories SET "+strings.Join(assignments, ", ")+" WHERE id = ?", append(arguments, id)...)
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
	condition, arguments := visibleCondition(scope)
	return repository.list(ctx, memoryColumns+"WHERE "+condition+" ORDER BY id", arguments...)
}

// ListActive implements memory.Repository.
func (repository *MemoryRepository) ListActive(ctx context.Context, scope memory.Scope, today string) ([]memory.Memory, error) {
	condition, arguments := visibleCondition(scope)
	return repository.list(ctx, memoryColumns+"WHERE "+condition+" AND "+activeMemory+" ORDER BY id", append(arguments, today)...)
}

// visibleCondition selects the global memories and those of exactly scope.
func visibleCondition(scope memory.Scope) (string, []any) {
	scope = scope.Normalize()
	if scope.ChatID == nil {
		return "chat_id IS NULL", []any{}
	}
	return "(chat_id IS NULL OR (chat_id = ? AND message_thread_id IS ?))", []any{*scope.ChatID, scope.ThreadID}
}

// ListBySourceAdvice returns the memories saved from any of the advice, ordered by id.
func (repository *MemoryRepository) ListBySourceAdvice(ctx context.Context, adviceIDs []int64) ([]memory.Memory, error) {
	return repository.list(ctx, memoryColumns+"WHERE source_advice_id IN ? ORDER BY id", adviceIDs)
}

// Tags implements memory.Repository.
func (repository *MemoryRepository) Tags(ctx context.Context) ([]string, error) {
	tags := []string{}
	if err := repository.db.WithContext(ctx).Raw("SELECT DISTINCT tag FROM memories WHERE tag IS NOT NULL ORDER BY tag").Scan(&tags).Error; err != nil {
		return nil, fmt.Errorf("list memory tags: %w", err)
	}
	return tags, nil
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
