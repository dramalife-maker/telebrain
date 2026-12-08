// Package query holds the long-term memory read use cases.
package query

import (
	"context"
	"fmt"
	"slices"
	"time"

	"telebrain/domain/memory"
)

// ListVisibleMemories lists what a viewer sees.
type ListVisibleMemories struct {
	repository memory.Repository
}

// NewListVisibleMemories creates the query.
func NewListVisibleMemories(repository memory.Repository) *ListVisibleMemories {
	return &ListVisibleMemories{repository: repository}
}

// Handle returns the global memories and those of exactly the viewer's scope, ordered by id.
func (query *ListVisibleMemories) Handle(ctx context.Context, viewer memory.Scope) ([]memory.Memory, error) {
	memories, err := query.repository.ListVisible(ctx, viewer.Normalize())
	if err != nil {
		return nil, fmt.Errorf("list memories: %w", err)
	}
	return memories, nil
}

// ListAllMemories lists every memory.
type ListAllMemories struct {
	repository memory.Repository
}

// NewListAllMemories creates the query.
func NewListAllMemories(repository memory.Repository) *ListAllMemories {
	return &ListAllMemories{repository: repository}
}

// Handle returns every memory ordered by id.
func (query *ListAllMemories) Handle(ctx context.Context) ([]memory.Memory, error) {
	memories, err := query.repository.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list all memories: %w", err)
	}
	return memories, nil
}

// ListActiveMemories lists what a viewer sees that has not expired.
type ListActiveMemories struct {
	repository memory.Repository
	now        func() time.Time
}

// NewListActiveMemories creates the query; now is time.Now in production.
func NewListActiveMemories(repository memory.Repository, now func() time.Time) *ListActiveMemories {
	return &ListActiveMemories{repository: repository, now: now}
}

// Handle returns the memories of ListVisibleMemories whose expiry day, in Taiwan, has not passed.
func (query *ListActiveMemories) Handle(ctx context.Context, viewer memory.Scope) ([]memory.Memory, error) {
	memories, err := query.repository.ListActive(ctx, viewer.Normalize(), memory.Today(query.now()))
	if err != nil {
		return nil, fmt.Errorf("list active memories: %w", err)
	}
	return memories, nil
}

// HandleWithoutHabits is Handle without the memories tagged memory.TagHabit, for a viewer that must not read the habits
// of the owner.
func (query *ListActiveMemories) HandleWithoutHabits(ctx context.Context, viewer memory.Scope) ([]memory.Memory, error) {
	memories, err := query.Handle(ctx, viewer)
	return slices.DeleteFunc(memories, func(stored memory.Memory) bool { return stored.Tag == memory.TagHabit }), err
}

// ListMemoryTags lists the tags in use.
type ListMemoryTags struct {
	repository memory.Repository
}

// NewListMemoryTags creates the query.
func NewListMemoryTags(repository memory.Repository) *ListMemoryTags {
	return &ListMemoryTags{repository: repository}
}

// Handle returns the distinct tags in lexical order.
func (query *ListMemoryTags) Handle(ctx context.Context) ([]string, error) {
	tags, err := query.repository.Tags(ctx)
	if err != nil {
		return nil, fmt.Errorf("list memory tags: %w", err)
	}
	return tags, nil
}
