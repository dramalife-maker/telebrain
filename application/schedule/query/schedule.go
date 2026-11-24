// Package query holds the schedule read use cases.
package query

import (
	"context"
	"errors"
	"fmt"
	"time"

	scheduling "telebrain/application/schedule"
	"telebrain/domain/schedule"
)

// ListSchedules lists the schedules of the console.
type ListSchedules struct {
	repository schedule.Repository
}

// NewListSchedules creates the query.
func NewListSchedules(repository schedule.Repository) *ListSchedules {
	return &ListSchedules{repository: repository}
}

// Handle returns every schedule with its project name, or those matching a status filter (active, paused, failed or
// done); an empty filter or "all" keeps everything and any other filter matches nothing.
func (query *ListSchedules) Handle(ctx context.Context, status string) ([]schedule.Schedule, error) {
	rows, err := query.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list schedules: %w", err)
	}
	if status == "" || status == "all" {
		return rows, nil
	}
	kept := make([]schedule.Schedule, 0, len(rows))
	for _, row := range rows {
		if schedule.MatchesStatus(row, status) {
			kept = append(kept, row)
		}
	}
	return kept, nil
}

// ListForTool lists the first schedules in the order of the console for the brain's schedule_list.
type ListForTool struct {
	repository schedule.Repository
}

// NewListForTool creates the query.
func NewListForTool(repository schedule.Repository) *ListForTool {
	return &ListForTool{repository: repository}
}

// Handle returns at most limit schedules.
func (query *ListForTool) Handle(ctx context.Context, limit int) ([]schedule.Schedule, error) {
	rows, err := query.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list schedules: %w", err)
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

// GetSchedule reads one schedule.
type GetSchedule struct {
	repository schedule.Repository
}

// NewGetSchedule creates the query.
func NewGetSchedule(repository schedule.Repository) *GetSchedule {
	return &GetSchedule{repository: repository}
}

// Handle returns the schedule; a missing id is a *schedule.NotFoundError.
func (query *GetSchedule) Handle(ctx context.Context, id int64) (schedule.Schedule, error) {
	row, err := query.repository.Get(ctx, id)
	if err != nil {
		return schedule.Schedule{}, fmt.Errorf("read schedule: %w", err)
	}
	if row == nil {
		return schedule.Schedule{}, &schedule.NotFoundError{ID: id}
	}
	return *row, nil
}

// PreviewRule computes when a rule would first run.
type PreviewRule struct {
	settings scheduling.SettingsSource
	now      func() time.Time
}

// NewPreviewRule creates the query; now is time.Now in production.
func NewPreviewRule(settings scheduling.SettingsSource, now func() time.Time) *PreviewRule {
	return &PreviewRule{settings: settings, now: now}
}

// Handle returns the next run of the rule in the scheduler's time zone; a rule that cannot be read or has
// passed is a *schedule.RuleError whose text carries no 「錯誤：」 prefix.
func (query *PreviewRule) Handle(ctx context.Context, cron string, isRecurring bool) (time.Time, error) {
	settings, err := query.settings.Handle(ctx)
	if err != nil {
		return time.Time{}, err
	}
	next, isFuture, err := schedule.NextAfter(isRecurring, cron, settings.Timezone, query.now())
	var bad schedule.BadSchedule
	switch {
	case errors.As(err, &bad):
		return time.Time{}, &schedule.RuleError{Message: bad.Error()}
	case err != nil:
		return time.Time{}, err
	case !isFuture:
		return time.Time{}, &schedule.RuleError{Message: fmt.Sprintf("%q 已經過去了，排這個時間永遠不會觸發。", cron)}
	}
	return next, nil
}

// ListDue lists the schedules that are due.
type ListDue struct {
	repository schedule.Repository
}

// NewListDue creates the query.
func NewListDue(repository schedule.Repository) *ListDue { return &ListDue{repository: repository} }

// Handle returns the active, unpaused schedules whose next run is not after now, earliest first.
func (query *ListDue) Handle(ctx context.Context, now time.Time) ([]schedule.Schedule, error) {
	rows, err := query.repository.Due(ctx, now)
	if err != nil {
		return nil, fmt.Errorf("list due schedules: %w", err)
	}
	return rows, nil
}
