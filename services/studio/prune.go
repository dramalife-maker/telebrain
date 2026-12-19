package studio

import (
	"context"
	"log/slog"
	"time"

	"telebrain/domain/homemessage"
	"telebrain/domain/studio"
)

const (
	// FirstPrune is the wait from the start to the first prune.
	FirstPrune = time.Minute
	// PruneInterval is the wait between two prunes.
	PruneInterval = 24 * time.Hour
)

// Prune deletes the worker output older than studio.LogRetentionDays and the events, PM lines, ended tasks and ended
// sessions older than studio.RetentionDays, and logs how many; a failure is a Warn line and the next prune tries again.
func (manager *Manager) Prune(ctx context.Context) {
	now := manager.now()
	pruned, err := manager.deps.Repo.Prune(ctx, now.AddDate(0, 0, -studio.LogRetentionDays), now.AddDate(0, 0, -studio.RetentionDays))
	if err != nil {
		slog.WarnContext(ctx, "studio rows not pruned", "error", err)
		return
	}
	slog.InfoContext(ctx, "studio rows pruned", "logs", pruned.Logs, "events", pruned.Events, "messages", pruned.Messages,
		"tasks", pruned.Tasks, "sessions", pruned.Sessions)
	if manager.deps.HomeMessages == nil {
		return
	}
	home, err := manager.deps.HomeMessages.Prune(ctx, now.AddDate(0, 0, -homemessage.RetentionDays))
	if err != nil {
		slog.WarnContext(ctx, "main-conversation messages not pruned", "error", err)
		return
	}
	slog.InfoContext(ctx, "main-conversation messages pruned", "messages", home)
}

// Pruner prunes the studio tables FirstPrune after Run starts and every PruneInterval after that.
type Pruner struct {
	manager *Manager
	wait    func(time.Duration) <-chan time.Time
}

// NewPruner creates the pruner of the manager.
func NewPruner(manager *Manager) *Pruner { return &Pruner{manager: manager, wait: time.After} }

// WithWait is the pruner with wait in place of time.After.
func (pruner *Pruner) WithWait(wait func(time.Duration) <-chan time.Time) *Pruner {
	pruner.wait = wait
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
		pruner.manager.Prune(ctx)
		delay = PruneInterval
	}
}
