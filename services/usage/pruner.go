// Package usage deletes the usage rows older than usage.RetentionDays.
package usage

import (
	"context"
	"log/slog"
	"time"

	"telebrain/domain/usage"

	"pkg/taipei"
)

const (
	// FirstPrune is the wait from start to the first prune.
	FirstPrune = time.Minute
	// PruneInterval is the wait between two prunes.
	PruneInterval = 24 * time.Hour
)

// Pruner deletes the usage rows that ended more than usage.RetentionDays before now, FirstPrune after Run starts and
// every PruneInterval after that. A failed prune is a Warn line and is tried again at the next one.
type Pruner struct {
	store usage.Repository
	now   func() time.Time
	wait  func(time.Duration) <-chan time.Time
}

// NewPruner creates the pruner of store.
func NewPruner(store usage.Repository) *Pruner {
	return &Pruner{store: store, now: taipei.Now, wait: time.After}
}

// WithClock is the pruner with now and wait in place of the real clock.
func (pruner *Pruner) WithClock(now func() time.Time, wait func(time.Duration) <-chan time.Time) *Pruner {
	pruner.now, pruner.wait = now, wait
	return pruner
}

// Run prunes until ctx ends.
func (pruner *Pruner) Run(ctx context.Context) {
	delay := FirstPrune
	for {
		select {
		case <-ctx.Done():
			return
		case <-pruner.wait(delay):
		}
		pruner.Prune(ctx)
		delay = PruneInterval
	}
}

// Prune deletes the expired rows once and logs how many.
func (pruner *Pruner) Prune(ctx context.Context) {
	deleted, err := pruner.store.Prune(ctx, pruner.now().AddDate(0, 0, -usage.RetentionDays))
	if err != nil {
		slog.WarnContext(ctx, "ai runs not pruned", "error", err)
		return
	}
	slog.InfoContext(ctx, "ai runs pruned", "deleted", deleted)
}
