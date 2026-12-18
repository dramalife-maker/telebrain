package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/usage"

	"gorm.io/gorm"
)

// AIRunRepository stores the ai_runs table.
type AIRunRepository struct {
	db *gorm.DB
}

var _ usage.Repository = (*AIRunRepository)(nil)

// NewAIRunRepository creates the repository on db.
func NewAIRunRepository(db *gorm.DB) *AIRunRepository {
	return &AIRunRepository{db: db}
}

type aiRunRow struct {
	EndedAt          models.Time
	Kind             string
	ScheduleID       *int64
	ScheduleTitle    *string
	StudioID         *int64
	StudioName       *string
	Agent            string
	Model            string
	Effort           string
	DurationMS       int64 `gorm:"column:duration_ms"`
	OK               bool  `gorm:"column:ok"`
	InputTokens      *int64
	OutputTokens     *int64
	CacheReadTokens  *int64
	CacheWriteTokens *int64
	ToolCalls        int64
}

// Record implements usage.Recorder.
func (repository *AIRunRepository) Record(ctx context.Context, run usage.Run) error {
	err := repository.db.WithContext(ctx).Exec(`INSERT INTO ai_runs (ended_at, kind, schedule_id, schedule_title, studio_id, studio_name, agent, model, effort,
			duration_ms, ok, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, tool_calls)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		stamp(run.EndedAt), run.Kind, run.ScheduleID, run.ScheduleTitle, run.StudioID, run.StudioName, run.Agent, run.Model, run.Effort,
		max(run.DurationMS, 0), run.OK, run.InputTokens, run.OutputTokens, run.CacheReadTokens, run.CacheWriteTokens, max(run.ToolCalls, 0)).Error
	if err != nil {
		return fmt.Errorf("record an ai run: %w", err)
	}
	return nil
}

// Since implements usage.Repository.
func (repository *AIRunRepository) Since(ctx context.Context, since time.Time) ([]usage.Run, error) {
	var rows []aiRunRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT ended_at, kind, schedule_id, schedule_title, studio_id, studio_name, agent, model, effort, duration_ms, ok,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, tool_calls
		FROM ai_runs WHERE ended_at >= ? ORDER BY ended_at, id`, stamp(since)).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read ai runs: %w", err)
	}
	runs := make([]usage.Run, 0, len(rows))
	for _, row := range rows {
		runs = append(runs, usage.Run{
			EndedAt: row.EndedAt.Time, Kind: row.Kind, ScheduleID: row.ScheduleID, ScheduleTitle: row.ScheduleTitle, StudioID: row.StudioID, StudioName: row.StudioName,
			Agent: row.Agent, Model: row.Model, Effort: row.Effort, DurationMS: row.DurationMS, OK: row.OK,
			InputTokens: row.InputTokens, OutputTokens: row.OutputTokens, CacheReadTokens: row.CacheReadTokens,
			CacheWriteTokens: row.CacheWriteTokens, ToolCalls: row.ToolCalls,
		})
	}
	return runs, nil
}

// FirstEndedAt implements usage.Repository.
func (repository *AIRunRepository) FirstEndedAt(ctx context.Context) (*time.Time, error) {
	var first sql.NullString
	if err := repository.db.WithContext(ctx).Raw(`SELECT min(ended_at) FROM ai_runs`).Scan(&first).Error; err != nil {
		return nil, fmt.Errorf("read the first ai run: %w", err)
	}
	if !first.Valid || first.String == "" {
		return nil, nil
	}
	var at models.Time
	if err := at.Scan(first.String); err != nil {
		return nil, fmt.Errorf("read the first ai run: %w", err)
	}
	return &at.Time, nil
}

// Prune implements usage.Repository.
func (repository *AIRunRepository) Prune(ctx context.Context, before time.Time) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(`DELETE FROM ai_runs WHERE ended_at < ?`, stamp(before))
	if result.Error != nil {
		return 0, fmt.Errorf("prune ai runs: %w", result.Error)
	}
	return result.RowsAffected, nil
}
