// Package query holds the long-term memory read use cases.
package query

import (
	"context"
	"fmt"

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
