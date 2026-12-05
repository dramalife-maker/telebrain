// Package fake holds an in-memory memory repository for tests.
package fake

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"telebrain/domain/memory"
)

// Memories is an in-memory memory.Repository.
type Memories struct {
	mutex  sync.Mutex
	rows   map[int64]memory.Memory
	lastID int64
	// FailWith makes every write fail with this error when set.
	FailWith error
	// FailReads makes ListAll fail with this error when set.
	FailReads error
}

var _ memory.Repository = (*Memories)(nil)

// NewMemories creates an empty repository.
func NewMemories() *Memories { return &Memories{rows: map[int64]memory.Memory{}} }

// Insert implements memory.Repository.
func (repository *Memories) Insert(_ context.Context, stored memory.Memory, _ time.Time) (int64, error) {
	if repository.FailWith != nil {
		return 0, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	repository.lastID++
	stored.ID = repository.lastID
	repository.rows[repository.lastID] = stored
	return repository.lastID, nil
}

// Count implements memory.Repository.
func (repository *Memories) Count(_ context.Context, scope memory.Scope) (int64, error) {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	var count int64
	for _, row := range repository.rows {
		if row.Scope.Equal(scope) {
			count++
		}
	}
	return count, nil
}

// Get implements memory.Repository.
func (repository *Memories) Get(_ context.Context, id int64) (memory.Memory, error) {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	row, isStored := repository.rows[id]
	if !isStored {
		return memory.Memory{}, memory.ErrNotFound
	}
	return row, nil
}

// UpdateFields implements memory.Repository.
func (repository *Memories) UpdateFields(_ context.Context, id int64, changes memory.Changes, _ time.Time) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	row, isStored := repository.rows[id]
	if !isStored {
		return memory.ErrNotFound
	}
	repository.rows[id] = changes.Apply(row)
	return nil
}

// Delete implements memory.Repository.
func (repository *Memories) Delete(_ context.Context, id int64) (bool, error) {
	if repository.FailWith != nil {
		return false, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	_, isStored := repository.rows[id]
	delete(repository.rows, id)
	return isStored, nil
}

func (repository *Memories) sorted(keep func(memory.Memory) bool) []memory.Memory {
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	var out []memory.Memory
	for _, row := range repository.rows {
		if keep(row) {
			out = append(out, row)
		}
	}
	sort.Slice(out, func(left, right int) bool { return out[left].ID < out[right].ID })
	return out
}

// ListVisible implements memory.Repository.
func (repository *Memories) ListVisible(_ context.Context, scope memory.Scope) ([]memory.Memory, error) {
	return repository.sorted(func(row memory.Memory) bool { return row.VisibleTo(scope) }), nil
}

// ListActive implements memory.Repository.
func (repository *Memories) ListActive(_ context.Context, scope memory.Scope, today string) ([]memory.Memory, error) {
	return repository.sorted(func(row memory.Memory) bool { return row.VisibleTo(scope) && !row.Expired(today) }), nil
}

// Tags implements memory.Repository.
func (repository *Memories) Tags(context.Context) ([]string, error) {
	var tags []string
	for _, row := range repository.sorted(func(row memory.Memory) bool { return row.Tag != "" }) {
		tags = append(tags, row.Tag)
	}
	slices.Sort(tags)
	return append([]string{}, slices.Compact(tags)...), nil
}

// ListAll implements memory.Repository.
func (repository *Memories) ListAll(context.Context) ([]memory.Memory, error) {
	if repository.FailReads != nil {
		return nil, repository.FailReads
	}
	return repository.sorted(func(memory.Memory) bool { return true }), nil
}
