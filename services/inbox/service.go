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

// Service runs the digest of a running configuration in the background: it looks for a due digest every poll, applies
// the retention settings every RetentionEvery and runs the advice every AdviceEvery.
type Service struct {
	Digest *Digest
	Root   Root
	State  domain.DigestStateRepository
	// Advice is the proactive advice; nil runs none.
	Advice *AdviceRunner
	// UserConnected reports whether the user account, which downloads the photos of the advice, is connected; nil is
	// always connected.
	UserConnected func() bool
	// Habits is the daily habit run; nil runs none.
	Habits *HabitRunner
	// Poll, RetentionEvery and AdviceEvery are DefaultPoll, DefaultRetentionEvery and DefaultAdviceTick when zero.
	Poll           time.Duration
	RetentionEvery time.Duration
	AdviceEvery    time.Duration

	// lastRetention and lastAdvice are when the retention and the advice last ran in the current run; Start clears them.
	lastRetention time.Time
	lastAdvice    time.Time
	// waitingSince is when the first advice run of the current run started to wait for the user account.
	waitingSince time.Time
}

// connectWait is how long the first advice run waits for the user account to connect, and connectRecheck how often it
// looks meanwhile.
const (
	connectWait    = 2 * time.Minute
	connectRecheck = 200 * time.Millisecond
)

// Start imports the watermark of the Rust implementation once, sends the confirmation lists and the failure notices of
// the digest to the home of config through client, and runs the background task until stop is called.
func (service *Service) Start(ctx context.Context, config settingsdomain.Config, client *telegram.Client) (stop func()) {
	if err := ImportWatermark(ctx, service.Root, service.State); err != nil {
		slog.ErrorContext(ctx, "could not import the digest watermark", "error", err)
	}
	home := Home{ChatID: config.Chat.GroupID, ThreadID: config.Chat.HomeThreadID}
	notifier := BotNotifier{Client: client, Home: home}
	// the group summaries have a place only in a split home chat
	var tell func(ctx context.Context, text string) error
	if client.HomeRouter() != nil {
		tell = notifier.Tell
	}
	detach := service.Digest.Attach(BotConfirmer{Client: client, Home: home}, notifier.Notify, tell)
	detachAdvice := func() {}
	if service.Advice != nil {
		service.Advice.Recover(ctx)
		detachAdvice = service.Advice.Attach(client)
	}
	detachHabits := func() {}
	if service.Habits != nil {
		detachHabits = service.Habits.Attach(client)
	}

	service.lastRetention, service.lastAdvice, service.waitingSince = time.Time{}, time.Time{}, time.Time{}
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
		service.Step(runCtx)
		for {
			// the advice that waits for the user account looks again without waiting for the next poll
			var recheck <-chan time.Time
			if service.lastAdvice.IsZero() && !service.waitingSince.IsZero() {
				recheck = time.After(connectRecheck)
			}
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				service.Step(runCtx)
			case <-recheck:
				service.adviceStep(runCtx, service.Digest.Now())
			}
		}
	}()
	return func() {
		cancel()
		running.Wait()
		detach()
		detachAdvice()
		detachHabits()
	}
}

// Step looks for a due digest, applies the retention settings when they are due and runs the advice when it is due; a
// failure is logged. The advice runs at the first step and then every AdviceEvery.
func (service *Service) Step(ctx context.Context) {
	if err := service.Digest.Tick(ctx); err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "inbox digest tick failed", "error", err)
	}
	now := service.Digest.Now()
	service.adviceStep(ctx, now)
	service.habitStep(ctx, now)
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

func (service *Service) habitStep(ctx context.Context, now time.Time) {
	if service.Habits == nil {
		return
	}
	result, err := service.Digest.Settings.Load(ctx)
	if err == nil && result.State == settingsdomain.LoadStateLoaded {
		err = service.Habits.Tick(ctx, result.Config)
	}
	if err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "inbox habit run failed", "error", err)
	}
}

func (service *Service) adviceStep(ctx context.Context, now time.Time) {
	if service.Advice == nil {
		return
	}
	every := service.AdviceEvery
	if every <= 0 {
		every = DefaultAdviceTick
	}
	if !service.lastAdvice.IsZero() && now.Sub(service.lastAdvice) < every {
		return
	}
	// the first run downloads photos, so it waits for the user account
	if service.lastAdvice.IsZero() && service.UserConnected != nil && !service.UserConnected() {
		if service.waitingSince.IsZero() {
			service.waitingSince = now
		}
		if now.Sub(service.waitingSince) < connectWait {
			return
		}
	}
	service.lastAdvice = now
	slog.InfoContext(ctx, "inbox advice step")
	result, err := service.Digest.Settings.Load(ctx)
	if err != nil || result.State != settingsdomain.LoadStateLoaded {
		if err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "inbox advice could not load the settings", "error", err)
		}
		return
	}
	delivered, err := service.Advice.Tick(ctx, result.Config)
	if err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "inbox advice tick failed", "error", err)
	}
	slog.InfoContext(ctx, "inbox advice tick finished", "delivered", delivered, "enabled", result.Config.Inbox.AdviceEnabled, "configured", result.Config.Inbox.UserClientConfigured)
}
