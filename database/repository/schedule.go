package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"telebrain/database/models"
	"telebrain/domain/schedule"

	"gorm.io/gorm"
)

// ScheduleRepository stores the schedules table.
type ScheduleRepository struct {
	db *gorm.DB
}

var _ schedule.Repository = (*ScheduleRepository)(nil)

// NewScheduleRepository creates the repository.
func NewScheduleRepository(db *gorm.DB) *ScheduleRepository { return &ScheduleRepository{db: db} }

const scheduleColumns = "s.id, s.title, s.kind, s.prompt, s.cron, s.is_recurring, s.next_run, s.status, s.chat_id, s.message_thread_id, " +
	"s.sphere, s.project_id, s.agent_type, s.agent_model, s.paused_at, s.last_run_at, s.last_result, s.last_error, s.created_at"

// scheduleRow is a schedules row with the name of its project.
type scheduleRow struct {
	models.Schedule
	ProjectName *string
}

func (row scheduleRow) toSchedule() schedule.Schedule {
	return schedule.Schedule{
		ID: row.ID, Title: row.Title, Kind: row.Kind, Prompt: row.Prompt, Cron: row.Cron, IsRecurring: row.IsRecurring,
		NextRun: instantOf(row.NextRun), Status: row.Status, ChatID: row.ChatID, ThreadID: row.MessageThreadID, Sphere: row.Sphere,
		ProjectID: row.ProjectID, ProjectName: row.ProjectName, AgentType: row.AgentType, AgentModel: row.AgentModel,
		PausedAt: instantOf(row.PausedAt), LastRunAt: instantOf(row.LastRunAt), LastResult: row.LastResult, LastError: row.LastError,
	}
}

func instantOf(stamp *models.Time) *time.Time {
	if stamp == nil || stamp.IsZero() {
		return nil
	}
	instant := stamp.Time
	return &instant
}

func stampOf(instant time.Time) models.Time { return models.Time{Time: instant} }

func (repository *ScheduleRepository) query(ctx context.Context, suffix string, arguments ...any) ([]schedule.Schedule, error) {
	var rows []scheduleRow
	statement := "SELECT " + scheduleColumns + ", p.name AS project_name FROM schedules s LEFT JOIN projects p ON p.id = s.project_id " + suffix
	if err := repository.db.WithContext(ctx).Raw(statement, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read schedules: %w", err)
	}
	schedules := make([]schedule.Schedule, 0, len(rows))
	for _, row := range rows {
		schedules = append(schedules, row.toSchedule())
	}
	return schedules, nil
}

// Add implements schedule.Repository.
func (repository *ScheduleRepository) Add(ctx context.Context, draft schedule.Draft, at time.Time) (int64, error) {
	row := models.Schedule{
		Title: draft.Title, Kind: draft.Kind, Prompt: draft.Prompt, Cron: draft.Cron, IsRecurring: draft.IsRecurring,
		NextRun: ptr(stampOf(draft.NextRun)), Status: schedule.StatusActive, ChatID: draft.ChatID, MessageThreadID: draft.ThreadID,
		Sphere: draft.Sphere, ProjectID: draft.ProjectID, AgentType: draft.AgentType, AgentModel: draft.AgentModel, CreatedAt: stampOf(at),
	}
	if err := repository.db.WithContext(ctx).Create(&row).Error; err != nil {
		return 0, fmt.Errorf("add schedule: %w", err)
	}
	return row.ID, nil
}

func ptr[T any](value T) *T { return &value }

// Get implements schedule.Repository.
func (repository *ScheduleRepository) Get(ctx context.Context, id int64) (*schedule.Schedule, error) {
	rows, err := repository.query(ctx, "WHERE s.id = ?", id)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// List implements schedule.Repository.
func (repository *ScheduleRepository) List(ctx context.Context) ([]schedule.Schedule, error) {
	return repository.query(ctx, "ORDER BY s.status = 'done', s.next_run IS NULL, s.next_run, s.id")
}

// Due implements schedule.Repository.
func (repository *ScheduleRepository) Due(ctx context.Context, now time.Time) ([]schedule.Schedule, error) {
	return repository.query(ctx, "WHERE s.status = 'active' AND s.paused_at IS NULL AND s.next_run IS NOT NULL AND s.next_run <= ? ORDER BY s.next_run, s.id", stampOf(now))
}

// Update implements schedule.Repository.
func (repository *ScheduleRepository) Update(ctx context.Context, id int64, update schedule.Update) (bool, error) {
	if update.IsEmpty() {
		return false, nil
	}
	var assignments []string
	var arguments []any
	set := func(column string, value any) {
		assignments = append(assignments, column+" = ?")
		arguments = append(arguments, value)
	}
	if update.Title != nil {
		set("title", *update.Title)
	}
	if update.Kind != nil {
		set("kind", *update.Kind)
	}
	if update.Prompt != nil {
		set("prompt", *update.Prompt)
	}
	if update.Cron != nil {
		set("cron", *update.Cron)
	}
	if update.IsRecurring != nil {
		set("is_recurring", *update.IsRecurring)
	}
	if update.NextRun != nil {
		set("next_run", stampOf(*update.NextRun))
	}
	if update.ChatID != nil {
		set("chat_id", *update.ChatID)
	}
	if update.ThreadID.Set {
		set("message_thread_id", update.ThreadID.Value)
	}
	if update.Sphere != nil {
		set("sphere", *update.Sphere)
	}
	if update.ProjectID.Set {
		set("project_id", update.ProjectID.Value)
	}
	if update.AgentType.Set {
		set("agent_type", update.AgentType.Value)
	}
	if update.AgentModel.Set {
		set("agent_model", update.AgentModel.Value)
	}
	arguments = append(arguments, id)
	return repository.exec(ctx, "update schedule", "UPDATE schedules SET "+strings.Join(assignments, ", ")+" WHERE id = ? AND status = 'active'", arguments...)
}

// Pause implements schedule.Repository.
func (repository *ScheduleRepository) Pause(ctx context.Context, id int64, at time.Time) (bool, error) {
	return repository.exec(ctx, "pause schedule", "UPDATE schedules SET paused_at = ? WHERE id = ? AND status = 'active' AND paused_at IS NULL", stampOf(at), id)
}

// Resume implements schedule.Repository.
func (repository *ScheduleRepository) Resume(ctx context.Context, id int64, next time.Time) (bool, error) {
	return repository.exec(ctx, "resume schedule", "UPDATE schedules SET paused_at = NULL, next_run = ? WHERE id = ? AND status = 'active' AND paused_at IS NOT NULL", stampOf(next), id)
}

// Delete implements schedule.Repository.
func (repository *ScheduleRepository) Delete(ctx context.Context, id int64) (bool, error) {
	return repository.exec(ctx, "delete schedule", "DELETE FROM schedules WHERE id = ?", id)
}

// Cancel implements schedule.Repository.
func (repository *ScheduleRepository) Cancel(ctx context.Context, id int64) (bool, error) {
	return repository.exec(ctx, "cancel schedule", "UPDATE schedules SET status = 'done' WHERE id = ? AND status = 'active'", id)
}

// Claim implements schedule.Repository.
func (repository *ScheduleRepository) Claim(ctx context.Context, id int64, expectedNext time.Time, advance schedule.Advance) (bool, error) {
	const guard = " WHERE id = ? AND status = 'active' AND paused_at IS NULL AND next_run = ?"
	if advance.IsDone {
		return repository.exec(ctx, "claim schedule", "UPDATE schedules SET status = 'done'"+guard, id, stampOf(expectedNext))
	}
	return repository.exec(ctx, "claim schedule", "UPDATE schedules SET next_run = ?"+guard, stampOf(advance.NextRun), id, stampOf(expectedNext))
}

// RecordRun implements schedule.Repository.
func (repository *ScheduleRepository) RecordRun(ctx context.Context, id int64, at time.Time, result string, detail *string) error {
	_, err := repository.exec(ctx, "record schedule run", "UPDATE schedules SET last_run_at = ?, last_result = ?, last_error = ? WHERE id = ?", stampOf(at), result, detail, id)
	return err
}

// exec runs a write and reports whether it changed a row.
func (repository *ScheduleRepository) exec(ctx context.Context, action, statement string, arguments ...any) (bool, error) {
	result := repository.db.WithContext(ctx).Exec(statement, arguments...)
	if result.Error != nil {
		return false, fmt.Errorf("%s: %w", action, result.Error)
	}
	return result.RowsAffected > 0, nil
}
