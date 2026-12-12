package query

import (
	"context"
	"fmt"
	"slices"

	memoryquery "telebrain/application/memory/query"
	"telebrain/domain/memory"
)

// ListShareableTags reads the memory tags an outside client can be given.
type ListShareableTags struct {
	memories *memoryquery.ListActiveMemories
}

// NewListShareableTags creates the query.
func NewListShareableTags(memories *memoryquery.ListActiveMemories) *ListShareableTags {
	return &ListShareableTags{memories: memories}
}

// Handle returns the distinct tags of the unexpired global memories in lexical order, without memory.TagHabit.
func (query *ListShareableTags) Handle(ctx context.Context) ([]string, error) {
	active, err := query.memories.HandleWithoutHabits(ctx, memory.Scope{})
	if err != nil {
		return nil, fmt.Errorf("list the shareable memory tags: %w", err)
	}
	tags := []string{}
	for _, stored := range active {
		if stored.IsGlobal() && stored.Tag != "" && stored.Tag != memory.TagHabit {
			tags = append(tags, stored.Tag)
		}
	}
	slices.Sort(tags)
	return slices.Compact(tags), nil
}
