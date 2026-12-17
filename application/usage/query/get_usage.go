// Package query holds the usage read use case.
package query

import (
	"context"
	"fmt"
	"time"

	"telebrain/domain/usage"

	"pkg/taipei"
)

// Usage is the summary of a range and the end of the oldest stored run, nil when there is none.
type Usage struct {
	usage.Summary
	FirstRecordedAt *time.Time
}

// GetUsage sums the stored AI turns of a range.
type GetUsage struct {
	store usage.Repository
	now   func() time.Time
}

// NewGetUsage creates the use case on store.
func NewGetUsage(store usage.Repository) *GetUsage {
	return &GetUsage{store: store, now: taipei.Now}
}

// WithClock is the use case with now in place of the real clock.
func (query *GetUsage) WithClock(now func() time.Time) *GetUsage {
	query.now = now
	return query
}

// Handle sums the range text names; an unknown range is the last 7 days.
func (query *GetUsage) Handle(ctx context.Context, rangeText string) (Usage, error) {
	now := query.now()
	period := usage.ParseRange(rangeText)
	runs, err := query.store.Since(ctx, period.Start(now))
	if err != nil {
		return Usage{}, fmt.Errorf("read usage: %w", err)
	}
	first, err := query.store.FirstEndedAt(ctx)
	if err != nil {
		return Usage{}, fmt.Errorf("read usage: %w", err)
	}
	return Usage{Summary: usage.Summarize(runs, period, now), FirstRecordedAt: first}, nil
}
