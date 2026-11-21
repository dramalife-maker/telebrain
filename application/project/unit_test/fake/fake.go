// Package fake holds an in-memory project repository for tests.
package fake

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"telebrain/domain/project"
)

// Projects is an in-memory project.Repository.
type Projects struct {
	mutex  sync.Mutex
	rows   map[int64]project.Project
	lastID int64
	// FailWith makes every call fail with this error when set.
	FailWith error
}

var _ project.Repository = (*Projects)(nil)

// NewProjects creates an empty repository.
func NewProjects() *Projects { return &Projects{rows: map[int64]project.Project{}} }

func (repository *Projects) nameTaken(name string, except int64) bool {
	for id, row := range repository.rows {
		if id != except && strings.EqualFold(row.Name, name) {
			return true
		}
	}
	return false
}

// List implements project.Repository.
func (repository *Projects) List(context.Context) ([]project.Project, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	var out []project.Project
	for _, row := range repository.rows {
		out = append(out, row)
	}
	sort.Slice(out, func(left, right int) bool { return out[left].Name < out[right].Name })
	return out, nil
}

// Get implements project.Repository.
func (repository *Projects) Get(_ context.Context, id int64) (*project.Project, error) {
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

// Find implements project.Repository.
func (repository *Projects) Find(_ context.Context, name string) (*project.Project, error) {
	if repository.FailWith != nil {
		return nil, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	for _, row := range repository.rows {
		if strings.EqualFold(row.Name, name) {
			found := row
			return &found, nil
		}
	}
	return nil, nil
}

// Create implements project.Repository.
func (repository *Projects) Create(_ context.Context, draft project.Draft, _ time.Time) (int64, error) {
	if repository.FailWith != nil {
		return 0, repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	if repository.nameTaken(draft.Name, 0) {
		return 0, project.DuplicateName(draft.Name)
	}
	repository.lastID++
	repository.rows[repository.lastID] = fromDraft(repository.lastID, draft)
	return repository.lastID, nil
}

// Update implements project.Repository.
func (repository *Projects) Update(_ context.Context, id int64, draft project.Draft) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	if _, isStored := repository.rows[id]; !isStored {
		return project.NotFoundID(id)
	}
	if repository.nameTaken(draft.Name, id) {
		return project.DuplicateName(draft.Name)
	}
	repository.rows[id] = fromDraft(id, draft)
	return nil
}

// Delete implements project.Repository.
func (repository *Projects) Delete(_ context.Context, id int64) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	if _, isStored := repository.rows[id]; !isStored {
		return project.NotFoundID(id)
	}
	delete(repository.rows, id)
	return nil
}

// SetWritable implements project.Repository.
func (repository *Projects) SetWritable(_ context.Context, name string, writable bool) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	for id, row := range repository.rows {
		if strings.EqualFold(row.Name, name) {
			row.Writable = writable
			repository.rows[id] = row
			return nil
		}
	}
	return project.NotFoundName(name)
}

// SetSystemPrompt implements project.Repository.
func (repository *Projects) SetSystemPrompt(_ context.Context, name string, prompt *string) error {
	if repository.FailWith != nil {
		return repository.FailWith
	}
	repository.mutex.Lock()
	defer repository.mutex.Unlock()
	for id, row := range repository.rows {
		if strings.EqualFold(row.Name, name) {
			row.SystemPrompt = prompt
			repository.rows[id] = row
			return nil
		}
	}
	return project.NotFoundName(name)
}

func fromDraft(id int64, draft project.Draft) project.Project {
	return project.Project{
		ID: id, Name: draft.Name, Path: draft.Path, Aliases: draft.Aliases, Writable: draft.Writable,
		Enabled: draft.Enabled, Description: draft.Description, SystemPrompt: draft.SystemPrompt,
	}
}
