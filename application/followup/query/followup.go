// Package query holds the followup read use cases.
package query

import (
	"context"
	"fmt"
	"time"

	"telebrain/domain/followup"
)

// ListFollowups lists up to a limit of followups.
type ListFollowups struct{ repository followup.Repository }

// NewListFollowups creates the query.
func NewListFollowups(repository followup.Repository) *ListFollowups {
	return &ListFollowups{repository: repository}
}

// Handle returns at most limit followups: active before abandoned before done, next run ascending.
func (query *ListFollowups) Handle(ctx context.Context, limit int) ([]followup.Followup, error) {
	rows, err := query.repository.List(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list followups: %w", err)
	}
	return rows, nil
}

// ByStatus returns at most limit followups of one status with their project names.
func (query *ListFollowups) ByStatus(ctx context.Context, status string, limit int) ([]followup.Followup, error) {
	rows, err := query.repository.ListByStatus(ctx, status, limit)
	if err != nil {
		return nil, fmt.Errorf("list followups by status: %w", err)
	}
	return rows, nil
}

// GetFollowup reads one followup.
type GetFollowup struct{ repository followup.Repository }

// NewGetFollowup creates the query.
func NewGetFollowup(repository followup.Repository) *GetFollowup {
	return &GetFollowup{repository: repository}
}

// Handle returns the followup, or nil.
func (query *GetFollowup) Handle(ctx context.Context, id int64) (*followup.Followup, error) {
	return query.repository.Get(ctx, id)
}

// ListDueFollowups lists the followups the runner has to run.
type ListDueFollowups struct{ repository followup.Repository }

// NewListDueFollowups creates the query.
func NewListDueFollowups(repository followup.Repository) *ListDueFollowups {
	return &ListDueFollowups{repository: repository}
}

// Handle returns the active followups due at now.
func (query *ListDueFollowups) Handle(ctx context.Context, now time.Time) ([]followup.Followup, error) {
	return query.repository.Due(ctx, now)
}

// ListPendingNotices lists the results the brain has not been given.
type ListPendingNotices struct{ repository followup.Repository }

// NewListPendingNotices creates the query.
func NewListPendingNotices(repository followup.Repository) *ListPendingNotices {
	return &ListPendingNotices{repository: repository}
}

// Handle returns the done followups with a result the brain session has not received, by id.
func (query *ListPendingNotices) Handle(ctx context.Context) ([]followup.Followup, error) {
	return query.repository.PendingNotices(ctx)
}
