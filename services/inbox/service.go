package inbox

import (
	"context"
	"log/slog"
	"sync"
	"time"

	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// Tuning of the inbox background task; the zero value is the production tuning.
const (
	// DefaultPoll is how often the task looks for a due digest.
	DefaultPoll = 30 * time.Second
	// DefaultRetentionEvery is how often the retention settings are applied.
	DefaultRetentionEvery = time.Hour
)

// Service runs the digest of a running configuration in the background: it looks for a due digest every poll and applies
// the retention settings every RetentionEvery.
type Service struct {
	Digest *Digest
	Root   Root
	State  domain.DigestStateRepository
	// Poll and RetentionEvery are DefaultPoll and DefaultRetentionEvery when zero.
	Poll           time.Duration
	RetentionEvery time.Duration

	lastRetention time.Time
}

// Start imports the watermark of the Rust implementation once, sends the confirmation lists and the failure notices of
// the digest to the home of config through client, and runs the background task until stop is called.
func (service *Service) Start(ctx context.Context, config settingsdomain.Config, client *telegram.Client) (stop func()) {
	if err := ImportWatermark(ctx, service.Root, service.State); err != nil {
		slog.ErrorContext(ctx, "could not import the digest watermark", "error", err)
	}
	home := Home{ChatID: config.Chat.GroupID, ThreadID: config.Chat.HomeThreadID}
	notifier := BotNotifier{Client: client, Home: home}
	detach := service.Digest.Attach(BotConfirmer{Client: client, Home: home}, notifier.Notify)

	runCtx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	running.Add(1)
	go func() {
		defer running.Done()
		poll := service.Poll
		if poll <= 0 {
			poll = DefaultPoll
		}
		ticker := time.NewTicker(poll)
		defer ticker.Stop()
		for {
			service.Step(runCtx)
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		cancel()
		running.Wait()
		detach()
	}
}

// Step looks for a due digest and applies the retention settings when they are due; a failure is logged.
func (service *Service) Step(ctx context.Context) {
	if err := service.Digest.Tick(ctx); err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "inbox digest tick failed", "error", err)
	}
	now := service.Digest.Now()
	every := service.RetentionEvery
	if every <= 0 {
		every = DefaultRetentionEvery
	}
	if service.lastRetention.IsZero() || now.Sub(service.lastRetention) >= every {
		service.lastRetention = now
		if err := service.Digest.Retain(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "inbox retention failed", "error", err)
		}
	}
}
