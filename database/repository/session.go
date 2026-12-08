package repository

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"telebrain/database/models"
	"telebrain/domain/session"

	"gorm.io/gorm"
)

// SessionRepository stores the sessions table; chat and topic ids are INTEGER columns and decimal text at this boundary.
type SessionRepository struct {
	db *gorm.DB
}

var _ session.Repository = (*SessionRepository)(nil)

// NewSessionRepository creates the repository.
func NewSessionRepository(db *gorm.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

type sessionRow struct {
	ChatID         int64
	ThreadID       *int64
	AgentSessionID string
	Agent          *string
	SystemPrompt   *string
	Summary        *string
}

// parseChatID reads a decimal chat id.
func parseChatID(text string) (int64, error) {
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("chat id %q is not an integer", text)
	}
	return value, nil
}

// parseThreadID reads an optional decimal topic id; nil is the main conversation.
func parseThreadID(text *string) (*int64, error) {
	if text == nil {
		return nil, nil
	}
	value, err := strconv.ParseInt(*text, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("thread id %q is not an integer", *text)
	}
	return &value, nil
}

func formatThreadID(value *int64) *string {
	if value == nil {
		return nil
	}
	text := strconv.FormatInt(*value, 10)
	return &text
}

// Get implements session.Repository.
func (repository *SessionRepository) Get(ctx context.Context, chatID string, threadID *string) (*session.Record, error) {
	chat, thread, err := parseConversation(chatID, threadID)
	if err != nil {
		return nil, err
	}
	var rows []sessionRow
	err = repository.db.WithContext(ctx).Raw(
		"SELECT chat_id, thread_id, agent_session_id, agent, system_prompt, summary "+
			"FROM sessions WHERE chat_id = ? AND thread_id IS ?", chat, thread,
	).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read session: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	row := rows[0]
	return &session.Record{
		ChatID: strconv.FormatInt(row.ChatID, 10), ThreadID: formatThreadID(row.ThreadID), AgentSessionID: row.AgentSessionID, Agent: row.Agent,
		SystemPrompt: row.SystemPrompt, Summary: row.Summary,
	}, nil
}

func parseConversation(chatID string, threadID *string) (int64, *int64, error) {
	chat, err := parseChatID(chatID)
	if err != nil {
		return 0, nil, err
	}
	thread, err := parseThreadID(threadID)
	if err != nil {
		return 0, nil, err
	}
	return chat, thread, nil
}

// Upsert implements session.Repository.
func (repository *SessionRepository) Upsert(ctx context.Context, record session.Record, at time.Time) error {
	chat, thread, err := parseConversation(record.ChatID, record.ThreadID)
	if err != nil {
		return fmt.Errorf("write session: %w", err)
	}
	stamp := models.Time{Time: at}
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		update := tx.Exec(
			"UPDATE sessions SET agent_session_id = ?, agent = ?, system_prompt = ?, updated_at = ? "+
				"WHERE chat_id = ? AND thread_id IS ?",
			record.AgentSessionID, record.Agent, record.SystemPrompt, stamp, chat, thread,
		)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected > 0 {
			return nil
		}
		return tx.Exec(
			"INSERT INTO sessions (chat_id, thread_id, agent_session_id, agent, system_prompt, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
			chat, thread, record.AgentSessionID, record.Agent, record.SystemPrompt, stamp,
		).Error
	})
	if err != nil {
		return fmt.Errorf("write session: %w", err)
	}
	return nil
}

// Delete implements session.Repository.
func (repository *SessionRepository) Delete(ctx context.Context, chatID string, threadID *string) error {
	chat, thread, err := parseConversation(chatID, threadID)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	if err := repository.db.WithContext(ctx).Exec("DELETE FROM sessions WHERE chat_id = ? AND thread_id IS ?", chat, thread).Error; err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteChat implements session.Repository.
func (repository *SessionRepository) DeleteChat(ctx context.Context, chatID string) error {
	chat, err := parseChatID(chatID)
	if err != nil {
		return fmt.Errorf("delete the sessions of a chat: %w", err)
	}
	if err := repository.db.WithContext(ctx).Exec("DELETE FROM sessions WHERE chat_id = ?", chat).Error; err != nil {
		return fmt.Errorf("delete the sessions of a chat: %w", err)
	}
	return nil
}

// SetSummary implements session.Repository.
func (repository *SessionRepository) SetSummary(ctx context.Context, chatID string, threadID *string, summary string, at time.Time) error {
	chat, thread, err := parseConversation(chatID, threadID)
	if err != nil {
		return fmt.Errorf("write session summary: %w", err)
	}
	var value *string
	if summary != "" {
		value = &summary
	}
	err = repository.db.WithContext(ctx).Exec(
		"UPDATE sessions SET summary = ?, updated_at = ? WHERE chat_id = ? AND thread_id IS ?", value, models.Time{Time: at}, chat, thread,
	).Error
	if err != nil {
		return fmt.Errorf("write session summary: %w", err)
	}
	return nil
}

type sessionListingRow struct {
	ChatID         int64
	ThreadID       *int64
	AgentSessionID string
	Agent          *string
	ProjectName    *string
	Summary        *string
	UpdatedAt      models.Time
}

// List implements session.Repository.
func (repository *SessionRepository) List(ctx context.Context) ([]session.Listing, error) {
	var rows []sessionListingRow
	err := repository.db.WithContext(ctx).Raw(
		"SELECT chat_id, thread_id, agent_session_id, agent, summary, updated_at FROM sessions ORDER BY updated_at DESC",
	).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	listings := make([]session.Listing, 0, len(rows))
	for _, row := range rows {
		listings = append(listings, session.Listing{
			ChatID: strconv.FormatInt(row.ChatID, 10), ThreadID: formatThreadID(row.ThreadID), AgentSessionID: row.AgentSessionID, Agent: row.Agent,
			ProjectName: row.ProjectName, Summary: row.Summary, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return listings, nil
}
