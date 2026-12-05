// Package command holds the long-term memory write use cases; each publishes the memory topic after its write succeeds.
package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/memory"
)

// AddMemory stores a memory.
type AddMemory struct {
	repository memory.Repository
	publisher  event.Publisher
	now        func() time.Time
}

// NewAddMemory creates the command; now is time.Now in production.
func NewAddMemory(repository memory.Repository, publisher event.Publisher, now func() time.Time) *AddMemory {
	return &AddMemory{repository: repository, publisher: publisher, now: now}
}

// AddInput is a new memory; an empty Title, Tag or ExpiresAt is absent.
type AddInput struct {
	Content               string
	Scope                 memory.Scope
	Title, Tag, ExpiresAt string
}

// Handle validates the fields, refuses a scope that already holds memory.MaxCount memories, expired ones included,
// and stores the memory. A scope without a chat is global. Failures are memory.ErrEmpty, memory.ErrTooLong,
// memory.ErrTitleTooLong, memory.ErrTagTooLong, memory.ErrExpiryFormat and memory.ErrAtLimit.
func (command *AddMemory) Handle(ctx context.Context, input AddInput) (memory.Memory, error) {
	cleaned, err := memory.Changes{Content: &input.Content, Title: &input.Title, Tag: &input.Tag, ExpiresAt: &input.ExpiresAt}.Clean()
	if err != nil {
		return memory.Memory{}, err
	}
	scope := input.Scope.Normalize()
	count, err := command.repository.Count(ctx, scope)
	if err != nil {
		return memory.Memory{}, fmt.Errorf("count memories: %w", err)
	}
	if count >= memory.MaxCount {
		return memory.Memory{}, memory.ErrAtLimit
	}
	stored := cleaned.Apply(memory.Memory{Scope: scope})
	stored.ID, err = command.repository.Insert(ctx, stored, command.now())
	if err != nil {
		return memory.Memory{}, fmt.Errorf("insert memory: %w", err)
	}
	command.publisher.Publish(event.TopicMemory)
	return stored, nil
}

// UpdateInput is a change of some fields; Viewer is the scope the caller works from.
type UpdateInput struct {
	ID      int64
	Changes memory.Changes
	Viewer  memory.Scope
	Access  memory.Access
}

// UpdateMemory changes the fields of a memory.
type UpdateMemory struct {
	repository memory.Repository
	publisher  event.Publisher
	now        func() time.Time
}

// NewUpdateMemory creates the command; now is time.Now in production.
func NewUpdateMemory(repository memory.Repository, publisher event.Publisher, now func() time.Time) *UpdateMemory {
	return &UpdateMemory{repository: repository, publisher: publisher, now: now}
}

// Handle validates the changes, then makes them to a memory the caller may change; the scope stays.
// A missing memory and one the caller may not change are both memory.ErrNotFound; changes that set no field are
// memory.ErrNoChanges.
func (command *UpdateMemory) Handle(ctx context.Context, input UpdateInput) (memory.Memory, error) {
	if input.Changes.IsEmpty() {
		return memory.Memory{}, memory.ErrNoChanges
	}
	cleaned, err := input.Changes.Clean()
	if err != nil {
		return memory.Memory{}, err
	}
	stored, err := command.repository.Get(ctx, input.ID)
	if err != nil {
		if errors.Is(err, memory.ErrNotFound) {
			return memory.Memory{}, err
		}
		return memory.Memory{}, fmt.Errorf("read memory: %w", err)
	}
	if !input.Access.Allows(stored, input.Viewer) {
		return memory.Memory{}, memory.ErrNotFound
	}
	if err := command.repository.UpdateFields(ctx, input.ID, cleaned, command.now()); err != nil {
		if errors.Is(err, memory.ErrNotFound) {
			return memory.Memory{}, err
		}
		return memory.Memory{}, fmt.Errorf("update memory: %w", err)
	}
	command.publisher.Publish(event.TopicMemory)
	return cleaned.Apply(stored), nil
}

// RemoveMemory deletes a memory.
type RemoveMemory struct {
	repository memory.Repository
	publisher  event.Publisher
}

// NewRemoveMemory creates the command.
func NewRemoveMemory(repository memory.Repository, publisher event.Publisher) *RemoveMemory {
	return &RemoveMemory{repository: repository, publisher: publisher}
}

// Handle deletes a memory the caller may change and reports whether one was deleted;
// a missing memory and one the caller may not change both report false.
func (command *RemoveMemory) Handle(ctx context.Context, id int64, viewer memory.Scope, access memory.Access) (bool, error) {
	stored, err := command.repository.Get(ctx, id)
	if err != nil {
		if errors.Is(err, memory.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("read memory: %w", err)
	}
	if !access.Allows(stored, viewer) {
		return false, nil
	}
	removed, err := command.repository.Delete(ctx, id)
	if err != nil {
		return false, fmt.Errorf("delete memory: %w", err)
	}
	if removed {
		command.publisher.Publish(event.TopicMemory)
	}
	return removed, nil
}
