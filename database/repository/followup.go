package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/followup"

	"gorm.io/gorm"
)

// FollowupRepository stores the followups table.
type FollowupRepository struct {
	db *gorm.DB
}

var _ followup.Repository = (*FollowupRepository)(nil)

// NewFollowupRepository creates the repository.
func NewFollowupRepository(db *gorm.DB) *FollowupRepository { return &FollowupRepository{db: db} }

const followupColumns = "id, title, prompt, chat_id, message_thread_id, agent_type, agent_model, project_id, next_run, interval_seconds, " +
	"attempt_count, status, result_summary, brain_notified"

// followupRow is a followups row as it is read.
type followupRow struct {
	ID              int64
	Title           string
	Prompt          string
	ChatID          int64
	MessageThreadID *int64
	AgentType       string
	AgentModel      *string
	ProjectID       *int64
	ProjectName     *string // only the ListByStatus query selects it
	NextRun         models.Time
	IntervalSeconds int64
	AttemptCount    int64
	Status          string
	ResultSummary   *string
	BrainNotified   bool
}

func (row followupRow) toFollowup() followup.Followup {
	return followup.Followup{
		ID: row.ID, Title: row.Title, Prompt: row.Prompt, ChatID: row.ChatID, ThreadID: row.MessageThreadID, AgentType: row.AgentType,
		AgentModel: row.AgentModel, ProjectID: row.ProjectID, ProjectName: row.ProjectName, NextRun: row.NextRun.Time, IntervalSeconds: row.IntervalSeconds,
		AttemptCount: row.AttemptCount, Status: row.Status, ResultSummary: row.ResultSummary, BrainNotified: row.BrainNotified,
	}
}

func (repository *FollowupRepository) query(ctx context.Context, suffix string, arguments ...any) ([]followup.Followup, error) {
	var rows []followupRow
	if err := repository.db.WithContext(ctx).Raw("SELECT "+followupColumns+" FROM followups "+suffix, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read followups: %w", err)
	}
	followups := make([]followup.Followup, 0, len(rows))
	for _, row := range rows {
		followups = append(followups, row.toFollowup())
	}
	return followups, nil
}

// Add implements followup.Repository.
func (repository *FollowupRepository) Add(ctx context.Context, draft followup.Draft, at time.Time) (int64, error) {
	row := models.Followup{
		Title: draft.Title, Prompt: draft.Prompt, ChatID: draft.ChatID, MessageThreadID: draft.ThreadID, AgentType: draft.AgentType,
		AgentModel: draft.AgentModel, ProjectID: draft.ProjectID, NextRun: stampOf(draft.NextRun), IntervalSeconds: draft.IntervalSeconds,
		Status: followup.StatusActive, CreatedAt: stampOf(at),
	}
	if err := repository.db.WithContext(ctx).Create(&row).Error; err != nil {
		return 0, fmt.Errorf("add followup: %w", err)
	}
	return row.ID, nil
}

// Get implements followup.Repository.
func (repository *FollowupRepository) Get(ctx context.Context, id int64) (*followup.Followup, error) {
	rows, err := repository.query(ctx, "WHERE id = ?", id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// List implements followup.Repository.
func (repository *FollowupRepository) List(ctx context.Context, limit int) ([]followup.Followup, error) {
	return repository.query(ctx, "ORDER BY status = 'done', status = 'abandoned', next_run, id LIMIT ?", limit)
}

// ListByStatus implements followup.Repository.
func (repository *FollowupRepository) ListByStatus(ctx context.Context, status string, limit int) ([]followup.Followup, error) {
	order := "f.id DESC"
	if status == followup.StatusActive {
		order = "f.next_run, f.id"
	}
	var rows []followupRow
	statement := "SELECT f.id, f.title, f.prompt, f.chat_id, f.message_thread_id, f.agent_type, f.agent_model, f.project_id, f.next_run, " +
		"f.interval_seconds, f.attempt_count, f.status, f.result_summary, f.brain_notified, p.name AS project_name " +
		"FROM followups f LEFT JOIN projects p ON p.id = f.project_id WHERE f.status = ? ORDER BY " + order + " LIMIT ?"
	if err := repository.db.WithContext(ctx).Raw(statement, status, limit).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read followups by status: %w", err)
	}
	followups := make([]followup.Followup, 0, len(rows))
	for _, row := range rows {
		followups = append(followups, row.toFollowup())
	}
	return followups, nil
}

// Due implements followup.Repository.
func (repository *FollowupRepository) Due(ctx context.Context, now time.Time) ([]followup.Followup, error) {
	return repository.query(ctx, "WHERE status = 'active' AND next_run <= ? ORDER BY id", stampOf(now))
}

// Claim implements followup.Repository.
func (repository *FollowupRepository) Claim(ctx context.Context, id int64, expectedNext, next time.Time) (*followup.Followup, error) {
	changed, err := repository.exec(ctx, "claim followup",
		"UPDATE followups SET attempt_count = attempt_count + 1, next_run = ? WHERE id = ? AND status = 'active' AND next_run = ?",
		stampOf(next), id, stampOf(expectedNext))
	if err != nil || !changed {
		return nil, err
	}
	return repository.Get(ctx, id)
}

// AbandonAtLimit implements followup.Repository.
func (repository *FollowupRepository) AbandonAtLimit(ctx context.Context, id int64) (bool, error) {
	return repository.exec(ctx, "abandon followup", "UPDATE followups SET status = 'abandoned' WHERE id = ? AND status = 'active' AND attempt_count >= ?", id, followup.MaxAttempts)
}

// Cancel implements followup.Repository.
func (repository *FollowupRepository) Cancel(ctx context.Context, id int64) (bool, error) {
	return repository.exec(ctx, "cancel followup", "UPDATE followups SET status = 'done' WHERE id = ? AND status = 'active'", id)
}

// Complete implements followup.Repository.
func (repository *FollowupRepository) Complete(ctx context.Context, id int64, summary string) (*followup.Followup, error) {
	changed, err := repository.exec(ctx, "complete followup", "UPDATE followups SET status = 'done', result_summary = ? WHERE id = ? AND status = 'active'", summary, id)
	if err != nil || !changed {
		return nil, err
	}
	return repository.Get(ctx, id)
}

// PendingNotices implements followup.Repository.
func (repository *FollowupRepository) PendingNotices(ctx context.Context) ([]followup.Followup, error) {
	return repository.query(ctx, "WHERE status = 'done' AND brain_notified = 0 AND result_summary IS NOT NULL ORDER BY id")
}

// MarkNotified implements followup.Repository.
func (repository *FollowupRepository) MarkNotified(ctx context.Context, id int64) (bool, error) {
	return repository.exec(ctx, "mark followup notified", "UPDATE followups SET brain_notified = 1 WHERE id = ? AND status = 'done' AND brain_notified = 0", id)
}

// exec runs a write and reports whether it changed a row.
func (repository *FollowupRepository) exec(ctx context.Context, action, statement string, arguments ...any) (bool, error) {
	result := repository.db.WithContext(ctx).Exec(statement, arguments...)
	if result.Error != nil {
		return false, fmt.Errorf("%s: %w", action, result.Error)
	}
	return result.RowsAffected > 0, nil
}
