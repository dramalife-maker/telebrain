// Package fake holds in-memory schedule collaborators for tests.
package fake

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"telebrain/domain/schedule"
)

// Schedules is an in-memory schedule.Repository.
type Schedules struct {
	mutex  sync.Mutex
	rows   map[int64]schedule.Schedule
	lastID int64
	// ProjectNames names the projects List fills in.
	ProjectNames map[int64]string
	// FailWith makes every call fail with this error when set.
	FailWith error
	// Hook runs, when set, between the read and the write of Resume and Pause so a test can change the row.
	Hook func(id int64)
}

var _ schedule.Repository = (*Schedules)(nil)

// NewSchedules creates an empty repository.
func NewSchedules() *Schedules {
	return &Schedules{rows: map[int64]schedule.Schedule{}, ProjectNames: map[int64]string{}}
}

// Add implements schedule.Repository.
func (repository *Schedules) Add(_ context.Context, draft schedule.Draft, _ time.Time) (int64, error) {
	if repository.FailWith != nil {
		return 0, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	repository.lastID++
	next := draft.NextRun
	repository.rows[repository.lastID] = schedule.Schedule{
		ID: repository.lastID, Title: draft.Title, Kind: draft.Kind, Prompt: draft.Prompt, Cron: draft.Cron, IsRecurring: draft.IsRecurring,
		NextRun: &next, Status: schedule.StatusActive, ChatID: draft.ChatID, ThreadID: draft.ThreadID, Sphere: draft.Sphere,
		ProjectID: draft.ProjectID, AgentType: draft.AgentType, AgentModel: draft.AgentModel,
	}
	return repository.lastID, nil
}

// Get implements schedule.Repository.
func (repository *Schedules) Get(_ context.Context, id int64) (*schedule.Schedule, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	row, isStored := repository.rows[id]
	if !isStored {
		return nil, nil
	}
	return &row, nil
}

// List implements schedule.Repository.
func (repository *Schedules) List(context.Context) ([]schedule.Schedule, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	rows := make([]schedule.Schedule, 0, len(repository.rows))
	for _, row := range repository.rows {
		if row.ProjectID != nil {
			if name, isNamed := repository.ProjectNames[*row.ProjectID]; isNamed {
				row.ProjectName = &name
			}
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(left, right int) bool { return listsBefore(rows[left], rows[right]) })
	return rows, nil
}

func listsBefore(left, right schedule.Schedule) bool {
	if (left.Status == schedule.StatusDone) != (right.Status == schedule.StatusDone) {
		return right.Status == schedule.StatusDone
	}
	if (left.NextRun == nil) != (right.NextRun == nil) {
		return right.NextRun == nil
	}
	if left.NextRun != nil && !left.NextRun.Equal(*right.NextRun) {
		return left.NextRun.Before(*right.NextRun)
	}
	return left.ID < right.ID
}

// Due implements schedule.Repository.
func (repository *Schedules) Due(ctx context.Context, now time.Time) ([]schedule.Schedule, error) {
	rows, err := repository.List(ctx)
	if err != nil {
		return nil, err
	}
	var due []schedule.Schedule
	for _, row := range rows {
		if row.Status == schedule.StatusActive && !row.IsPaused() && row.NextRun != nil && !row.NextRun.After(now) {
			due = append(due, row)
		}
	}
	return due, nil
}

func (repository *Schedules) change(id int64, apply func(*schedule.Schedule) bool) (bool, error) {
	if repository.FailWith != nil {
		return false, repository.FailWith
	}
	if repository.Hook != nil {
		repository.Hook(id)
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	row, isStored := repository.rows[id]
	if !isStored || !apply(&row) {
		return false, nil
	}
	repository.rows[id] = row
	return true, nil
}

// Update implements schedule.Repository.
func (repository *Schedules) Update(_ context.Context, id int64, update schedule.Update) (bool, error) {
	if update.IsEmpty() {
		return false, nil
	}
	return repository.change(id, func(row *schedule.Schedule) bool {
		if row.Status != schedule.StatusActive {
			return false
		}
		if update.Title != nil {
			row.Title = *update.Title
		}
		if update.Kind != nil {
			row.Kind = *update.Kind
		}
		if update.Prompt != nil {
			row.Prompt = *update.Prompt
		}
		if update.Cron != nil {
			row.Cron = *update.Cron
		}
		if update.IsRecurring != nil {
			row.IsRecurring = *update.IsRecurring
		}
		if update.NextRun != nil {
			next := *update.NextRun
			row.NextRun = &next
		}
		if update.ChatID != nil {
			row.ChatID = *update.ChatID
		}
		if update.ThreadID.Set {
			row.ThreadID = update.ThreadID.Value
		}
		if update.Sphere != nil {
			row.Sphere = *update.Sphere
		}
		if update.ProjectID.Set {
			row.ProjectID = update.ProjectID.Value
		}
		if update.AgentType.Set {
			row.AgentType = update.AgentType.Value
		}
		if update.AgentModel.Set {
			row.AgentModel = update.AgentModel.Value
		}
		return true
	})
}

// Pause implements schedule.Repository.
func (repository *Schedules) Pause(_ context.Context, id int64, at time.Time) (bool, error) {
	return repository.change(id, func(row *schedule.Schedule) bool {
		if row.Status != schedule.StatusActive || row.IsPaused() {
			return false
		}
		row.PausedAt = &at
		return true
	})
}

// Resume implements schedule.Repository.
func (repository *Schedules) Resume(_ context.Context, id int64, next time.Time) (bool, error) {
	return repository.change(id, func(row *schedule.Schedule) bool {
		if row.Status != schedule.StatusActive || !row.IsPaused() {
			return false
		}
		row.PausedAt, row.NextRun = nil, &next
		return true
	})
}

// Delete implements schedule.Repository.
func (repository *Schedules) Delete(_ context.Context, id int64) (bool, error) {
	if repository.FailWith != nil {
		return false, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	_, isStored := repository.rows[id]
	delete(repository.rows, id)
	return isStored, nil
}

// Cancel implements schedule.Repository.
func (repository *Schedules) Cancel(_ context.Context, id int64) (bool, error) {
	return repository.change(id, func(row *schedule.Schedule) bool {
		if row.Status != schedule.StatusActive {
			return false
		}
		row.Status = schedule.StatusDone
		return true
	})
}

// Claim implements schedule.Repository.
func (repository *Schedules) Claim(_ context.Context, id int64, expectedNext time.Time, advance schedule.Advance) (bool, error) {
	return repository.change(id, func(row *schedule.Schedule) bool {
		if row.Status != schedule.StatusActive || row.IsPaused() || row.NextRun == nil || !row.NextRun.Equal(expectedNext) {
			return false
		}
		if advance.IsDone {
			row.Status = schedule.StatusDone
		} else {
			next := advance.NextRun
			row.NextRun = &next
		}
		return true
	})
}

// RecordRun implements schedule.Repository.
func (repository *Schedules) RecordRun(_ context.Context, id int64, at time.Time, result string, detail *string) error {
	_, err := repository.change(id, func(row *schedule.Schedule) bool {
		row.LastRunAt, row.LastResult, row.LastError = &at, &result, detail
		return true
	})
	return err
}

// Put stores a ready-made schedule under its id, for tests that need a row in a particular state.
func (repository *Schedules) Put(row schedule.Schedule) {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	repository.rows[row.ID] = row
	repository.lastID = max(repository.lastID, row.ID)
}

// Projects is a fixed schedule.ProjectLookup.
type Projects struct {
	// Enabled maps the enabled project names to their ids; Disabled lists ids of projects that exist but are off.
	Enabled  map[string]int64
	Disabled []int64
}

var _ schedule.ProjectLookup = Projects{}

// Find implements schedule.ProjectLookup.
func (projects Projects) Find(_ context.Context, name string) (int64, bool, error) {
	id, found := projects.Enabled[name]
	return id, found, nil
}

// Names implements schedule.ProjectLookup.
func (projects Projects) Names(context.Context) ([]string, error) {
	names := make([]string, 0, len(projects.Enabled))
	for name := range projects.Enabled {
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

// Exists implements schedule.ProjectLookup.
func (projects Projects) Exists(_ context.Context, id int64) (bool, error) {
	for _, known := range projects.Enabled {
		if known == id {
			return true, nil
		}
	}
	return slices.Contains(projects.Disabled, id), nil
}

// Settings is a fixed settings source.
type Settings struct {
	Value schedule.Settings
	Err   error
}

// Handle returns the fixed settings.
func (settings Settings) Handle(context.Context) (schedule.Settings, error) {
	return settings.Value, settings.Err
}
