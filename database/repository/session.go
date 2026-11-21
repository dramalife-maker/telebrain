package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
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
func (repository *SessionRepository) Upsert(ctx context.Context, record session.Record, at time.Time) error {
	stamp := models.Time{Time: at}
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		update := tx.Exec(
			"UPDATE sessions SET acp_session_id = ?, agent = ?, project_id = ?, system_prompt = ?, updated_at = ? "+
				"WHERE chat_id = ? AND thread_id IS ?",
			record.ACPSessionID, record.Agent, record.ProjectID, record.SystemPrompt, stamp, record.ChatID, record.ThreadID,
		)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected > 0 {
			return nil
		}
		return tx.Exec(
			"INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent, project_id, system_prompt, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
			record.ChatID, record.ThreadID, record.ACPSessionID, record.Agent, record.ProjectID, record.SystemPrompt, stamp,
		).Error
	})
	if err != nil {
		return fmt.Errorf("write session: %w", err)
	}
	return nil
}

// SetSummary implements session.Repository.
func (repository *SessionRepository) SetSummary(ctx context.Context, chatID string, threadID *string, summary string, at time.Time) error {
	var value *string
	if summary != "" {
		value = &summary
	}
	err := repository.db.WithContext(ctx).Exec(
		"UPDATE sessions SET summary = ?, updated_at = ? WHERE chat_id = ? AND thread_id IS ?", value, models.Time{Time: at}, chatID, threadID,
	).Error
	if err != nil {
		return fmt.Errorf("write session summary: %w", err)
	}
	return nil
}

type sessionListingRow struct {
	ChatID       string
	ThreadID     *string
	ACPSessionID string `gorm:"column:acp_session_id"`
	Agent        string
	ProjectName  *string
	Summary      *string
	UpdatedAt    models.Time
}

// List implements session.Repository.
func (repository *SessionRepository) List(ctx context.Context) ([]session.Listing, error) {
	var rows []sessionListingRow
	err := repository.db.WithContext(ctx).Raw(
		"SELECT s.chat_id, s.thread_id, s.acp_session_id, s.agent, p.name AS project_name, s.summary, s.updated_at " +
			"FROM sessions s LEFT JOIN projects p ON p.id = s.project_id ORDER BY datetime(s.updated_at) DESC",
	).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	listings := make([]session.Listing, 0, len(rows))
	for _, row := range rows {
		listings = append(listings, session.Listing{
			ChatID: row.ChatID, ThreadID: row.ThreadID, ACPSessionID: row.ACPSessionID, Agent: row.Agent,
			ProjectName: row.ProjectName, Summary: row.Summary, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return listings, nil
}
