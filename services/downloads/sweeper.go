// Package downloads runs the background sweep that deletes the downloaded documents once their retention is over.
package downloads

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"telebrain/application/attachment/query"
)

// DefaultPollInterval is how often the sweep runs.
const DefaultPollInterval = 24 * time.Hour

// RetentionSource tells how long downloaded files are kept; it is read before every sweep.
type RetentionSource interface {
	Handle(ctx context.Context) (time.Duration, error)
}

// Cleaner deletes the files downloaded more than retention ago.
type Cleaner interface {
	Handle(ctx context.Context, retention time.Duration) (int, error)
}

// Sweeper deletes the expired downloads.
type Sweeper struct {
	retention RetentionSource
	cleaner   Cleaner
}

// NewSweeper creates the sweeper.
func NewSweeper(retention RetentionSource, cleaner Cleaner) *Sweeper {
	return &Sweeper{retention: retention, cleaner: cleaner}
}

// Sweep runs one round with the retention stored at this moment. A round that cannot read the settings or fails
// is logged and left for the next one.
func (sweeper *Sweeper) Sweep(ctx context.Context) {
	retention, err := sweeper.retention.Handle(ctx)
	if err != nil {
		if !errors.Is(err, query.ErrNoSettings) {
			slog.WarnContext(ctx, "could not read the download retention", "error", err)
		}
		return
	}
	cleaned, err := sweeper.cleaner.Handle(ctx, retention)
	if err != nil {
		slog.WarnContext(ctx, "cleaning the downloaded files failed", "error", err)
		return
	}
	if cleaned > 0 {
		slog.InfoContext(ctx, "cleaned the expired downloads", "count", cleaned)
	}
}

// Run sweeps now and then every interval until ctx ends.
func (sweeper *Sweeper) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		sweeper.Sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Options configure a running sweep.
type Options struct {
	// PollInterval is the time between sweeps; zero is DefaultPollInterval.
	PollInterval time.Duration
}

// Service starts and stops the sweep of the running configuration.
type Service struct {
	sweeper *Sweeper
}

// NewService creates the service.
func NewService(retention RetentionSource, cleaner Cleaner) *Service {
	return &Service{sweeper: NewSweeper(retention, cleaner)}
}

// Start runs the sweep in the background. The returned function stops it and waits for the round in progress; the
// sweep also stops with parent.
func (service *Service) Start(parent context.Context, options Options) (stop func()) {
	interval := options.PollInterval
	if interval <= 0 {
		interval = DefaultPollInterval
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.sweeper.Run(ctx, interval)
	}()
	return func() {
		cancel()
		<-done
	}
}
