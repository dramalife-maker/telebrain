package repository

import (
	"context"
	"fmt"

	"telebrain/domain/session"

	"gorm.io/gorm"
)

// SessionRepository stores the sessions table.
type SessionRepository struct {
	db *gorm.DB
}

var _ session.Repository = (*SessionRepository)(nil)

// NewSessionRepository creates the repository.
func NewSessionRepository(db *gorm.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

type sessionRow struct {
	ChatID       string
	ThreadID     *string
	ACPSessionID string `gorm:"column:acp_session_id"`
	Agent        string
	ProjectID    *int64
	SystemPrompt *string
	Summary      *string
}

// Get implements session.Repository.
func (repository *SessionRepository) Get(ctx context.Context, chatID string, threadID *string) (*session.Record, error) {
	var rows []sessionRow
	err := repository.db.WithContext(ctx).Raw(
		"SELECT chat_id, thread_id, acp_session_id, agent, project_id, system_prompt, summary "+
			"FROM sessions WHERE chat_id = ? AND thread_id IS ?", chatID, threadID,
	).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read session: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	row := rows[0]
	return &session.Record{
		ChatID: row.ChatID, ThreadID: row.ThreadID, ACPSessionID: row.ACPSessionID, Agent: row.Agent,
		ProjectID: row.ProjectID, SystemPrompt: row.SystemPrompt, Summary: row.Summary,
	}, nil
}

// Upsert implements session.Repository.
func (repository *SessionRepository) Upsert(ctx context.Context, record session.Record) error {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		update := tx.Exec(
			"UPDATE sessions SET acp_session_id = ?, agent = ?, project_id = ?, system_prompt = ?, updated_at = datetime('now') "+
				"WHERE chat_id = ? AND thread_id IS ?",
			record.ACPSessionID, record.Agent, record.ProjectID, record.SystemPrompt, record.ChatID, record.ThreadID,
		)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected > 0 {
			return nil
		}
		return tx.Exec(
			"INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent, project_id, system_prompt) VALUES (?, ?, ?, ?, ?, ?)",
			record.ChatID, record.ThreadID, record.ACPSessionID, record.Agent, record.ProjectID, record.SystemPrompt,
		).Error
	})
	if err != nil {
		return fmt.Errorf("write session: %w", err)
	}
	return nil
}
