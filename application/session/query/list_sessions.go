package query

import (
	"context"
	"fmt"

	"telebrain/domain/session"
)

// ListSessions lists the recorded agent sessions.
type ListSessions struct {
	repository session.Repository
}

// NewListSessions creates the query.
func NewListSessions(repository session.Repository) *ListSessions {
	return &ListSessions{repository: repository}
}

// Handle returns every session, the most recently updated first.
func (query *ListSessions) Handle(ctx context.Context) ([]session.Listing, error) {
	listings, err := query.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	return listings, nil
}
