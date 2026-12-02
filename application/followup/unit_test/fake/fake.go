// Package fake holds in-memory followup collaborators for tests.
package fake

import (
	"context"
	"sort"
	"sync"
	"time"

	"telebrain/domain/followup"
)

// Followups is an in-memory followup.Repository.
type Followups struct {
	mutex  sync.Mutex
	rows   map[int64]followup.Followup
	lastID int64
	// ProjectNames names the projects ListByStatus fills in.
	ProjectNames map[int64]string
	// FailWith makes every call fail with this error when set.
	FailWith error
	// AfterDue runs, when set, after Due has read the rows and before it returns, so a test can hold two callers
	// between reading and claiming.
	AfterDue func()
}

var _ followup.Repository = (*Followups)(nil)

// NewFollowups creates an empty repository.
func NewFollowups() *Followups {
	return &Followups{rows: map[int64]followup.Followup{}, ProjectNames: map[int64]string{}}
}

// Put stores a row as it is, giving it the next id when it has none.
func (repository *Followups) Put(row followup.Followup) int64 {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	if row.ID == 0 {
		repository.lastID++
		row.ID = repository.lastID
	} else {
		repository.lastID = max(repository.lastID, row.ID)
	}
	if row.Status == "" {
		row.Status = followup.StatusActive
	}
	repository.rows[row.ID] = row
	return row.ID
}

// Add implements followup.Repository.
func (repository *Followups) Add(_ context.Context, draft followup.Draft, _ time.Time) (int64, error) {
	if repository.FailWith != nil {
		return 0, repository.FailWith
	}
	return repository.Put(followup.Followup{
		Title: draft.Title, Prompt: draft.Prompt, ChatID: draft.ChatID, ThreadID: draft.ThreadID, AgentType: draft.AgentType,
		AgentModel: draft.AgentModel, ProjectID: draft.ProjectID, NextRun: draft.NextRun, IntervalSeconds: draft.IntervalSeconds,
	}), nil
}

// Get implements followup.Repository.
func (repository *Followups) Get(_ context.Context, id int64) (*followup.Followup, error) {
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

func (repository *Followups) sorted(keep func(followup.Followup) bool) []followup.Followup {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	var rows []followup.Followup
	for _, row := range repository.rows {
		if keep(row) {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(left, right int) bool { return rows[left].ID < rows[right].ID })
	return rows
}

// List implements followup.Repository.
func (repository *Followups) List(_ context.Context, limit int) ([]followup.Followup, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	rows := repository.sorted(func(followup.Followup) bool { return true })
	rank := func(row followup.Followup) int {
		switch row.Status {
		case followup.StatusDone:
			return 2
		case followup.StatusAbandoned:
			return 1
		}
		return 0
	}
	sort.SliceStable(rows, func(left, right int) bool {
		if rank(rows[left]) != rank(rows[right]) {
			return rank(rows[left]) < rank(rows[right])
		}
		return rows[left].NextRun.Before(rows[right].NextRun)
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

// ListByStatus implements followup.Repository.
func (repository *Followups) ListByStatus(_ context.Context, status string, limit int) ([]followup.Followup, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	rows := repository.sorted(func(row followup.Followup) bool { return row.Status == status })
	if status == followup.StatusActive {
		sort.SliceStable(rows, func(left, right int) bool { return rows[left].NextRun.Before(rows[right].NextRun) })
	} else {
		sort.SliceStable(rows, func(left, right int) bool { return rows[left].ID > rows[right].ID })
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	for index := range rows {
		if rows[index].ProjectID != nil {
			if name, isNamed := repository.ProjectNames[*rows[index].ProjectID]; isNamed {
				rows[index].ProjectName = &name
			}
		}
	}
	return rows, nil
}

// Due implements followup.Repository.
func (repository *Followups) Due(_ context.Context, now time.Time) ([]followup.Followup, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	rows := repository.sorted(func(row followup.Followup) bool {
		return row.Status == followup.StatusActive && !row.NextRun.After(now)
	})
	if repository.AfterDue != nil {
		repository.AfterDue()
	}
	return rows, nil
}

func (repository *Followups) change(id int64, apply func(*followup.Followup) bool) (*followup.Followup, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	row, isStored := repository.rows[id]
	if !isStored || !apply(&row) {
		return nil, nil
	}
	repository.rows[id] = row
	return &row, nil
}

// Claim implements followup.Repository.
func (repository *Followups) Claim(_ context.Context, id int64, expectedNext, next time.Time) (*followup.Followup, error) {
	return repository.change(id, func(row *followup.Followup) bool {
		if row.Status != followup.StatusActive || !row.NextRun.Equal(expectedNext) {
			return false
		}
		row.AttemptCount++
		row.NextRun = next
		return true
	})
}

// AbandonAtLimit implements followup.Repository.
func (repository *Followups) AbandonAtLimit(_ context.Context, id int64) (bool, error) {
	row, err := repository.change(id, func(row *followup.Followup) bool {
		if row.Status != followup.StatusActive || row.AttemptCount < followup.MaxAttempts {
			return false
		}
		row.Status = followup.StatusAbandoned
		return true
	})
	return row != nil, err
}

// Cancel implements followup.Repository.
func (repository *Followups) Cancel(_ context.Context, id int64) (bool, error) {
	row, err := repository.change(id, func(row *followup.Followup) bool {
		if row.Status != followup.StatusActive {
			return false
		}
		row.Status = followup.StatusDone
		return true
	})
	return row != nil, err
}

// Complete implements followup.Repository.
func (repository *Followups) Complete(_ context.Context, id int64, summary string) (*followup.Followup, error) {
	return repository.change(id, func(row *followup.Followup) bool {
		if row.Status != followup.StatusActive {
			return false
		}
		row.Status, row.ResultSummary = followup.StatusDone, &summary
		return true
	})
}

// PendingNotices implements followup.Repository.
func (repository *Followups) PendingNotices(context.Context) ([]followup.Followup, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	return repository.sorted(func(row followup.Followup) bool {
		return row.Status == followup.StatusDone && !row.BrainNotified && row.ResultSummary != nil
	}), nil
}

// MarkNotified implements followup.Repository.
func (repository *Followups) MarkNotified(_ context.Context, id int64) (bool, error) {
	row, err := repository.change(id, func(row *followup.Followup) bool {
		if row.Status != followup.StatusDone || row.BrainNotified {
			return false
		}
		row.BrainNotified = true
		return true
	})
	return row != nil, err
}
