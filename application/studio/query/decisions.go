package query

import (
	"context"

	"telebrain/domain/studio"
)

// Decisions reads the questions that wait for the owner.
type Decisions struct {
	repo studio.Repository
}

// NewDecisions creates the use case on repo.
func NewDecisions(repo studio.Repository) *Decisions { return &Decisions{repo: repo} }

// List returns every waiting decision, the one asked first at the top.
func (query *Decisions) List(ctx context.Context) ([]studio.Decision, error) {
	return query.repo.Decisions(ctx)
}

// Get returns one waiting decision; studio.ErrDecisionHandled when it no longer waits, studio.ErrNotFound for none.
func (query *Decisions) Get(ctx context.Context, id int64) (studio.Decision, error) {
	return query.repo.Decision(ctx, id)
}
