package todosync

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"telebrain/domain/todosync"
)

// Errors a manual trigger can fail with.
var (
	// ErrBusy is a trigger while a run is in progress.
	ErrBusy = todosync.ErrBusy
	// ErrNotReady is a trigger while no sync service is running.
	ErrNotReady = todosync.ErrNotReady
)

const (
	// DefaultInitialDelay is how long after the start the first run begins.
	DefaultInitialDelay = 5 * time.Minute
	// DefaultHour is the length of one interval hour.
	DefaultHour = time.Hour
)

// Runner makes sure one sync run executes at a time in the process and lets the console start a run by hand. The sync
// service that is running attaches its engine to it.
type Runner struct {
	running atomic.Bool

	mutex  sync.Mutex
	active *attached
}

type attached struct {
	engine *Engine
	ctx    context.Context
	runs   sync.WaitGroup
}

var _ todosync.Trigger = (*Runner)(nil)

// NewRunner creates a runner with no service attached.
func NewRunner() *Runner { return &Runner{} }

// IsRunning reports whether a run is in progress.
func (runner *Runner) IsRunning() bool { return runner.running.Load() }

func (runner *Runner) attach(ctx context.Context, engine *Engine) (detach func()) {
	service := &attached{engine: engine, ctx: ctx}
	runner.mutex.Lock()
	runner.active = service
	runner.mutex.Unlock()
	return func() {
		runner.mutex.Lock()
		if runner.active == service {
			runner.active = nil
		}
		runner.mutex.Unlock()
		service.runs.Wait()
	}
}

// Trigger starts a run in the background and returns at once: ErrBusy while a run is in progress, ErrNotReady when
// no service is attached.
func (runner *Runner) Trigger() error {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	if runner.active == nil {
		return ErrNotReady
	}
	if !runner.running.CompareAndSwap(false, true) {
		return ErrBusy
	}
	service := runner.active
	service.runs.Add(1)
	go func() {
		defer service.runs.Done()
		defer runner.running.Store(false)
		if err := service.engine.RunOnce(service.ctx); err != nil {
			slog.ErrorContext(service.ctx, "todo sync run did not finish", "error", err)
		}
	}()
	return nil
}

// begin takes the run flag for the loop of the service; false means a run is in progress.
func (runner *Runner) begin() bool { return runner.running.CompareAndSwap(false, true) }

func (runner *Runner) end() { runner.running.Store(false) }

// Options set the pace of the sync loop; zero values are the production pace.
type Options struct {
	Initial time.Duration
	Hour    time.Duration
	Now     func() time.Time
}

// Service runs the sync loop of the running configuration.
type Service struct {
	deps   Dependencies
	runner *Runner
}

// NewService creates the service.
func NewService(deps Dependencies, runner *Runner) *Service {
	return &Service{deps: deps, runner: runner}
}

// Start runs the loop in the background: the first run after Initial, then a run every interval_hours counted from the
// end of the previous run, the interval read again at each wait. Each round reads the feature switch first and does
// nothing while it is off or cannot be read; otherwise it fetches the parameter options and then runs. The returned
// function stops it and waits for the run in progress; the loop also stops with parent.
func (service *Service) Start(parent context.Context, options Options) (stop func()) {
	if options.Initial <= 0 {
		options.Initial = DefaultInitialDelay
	}
	if options.Hour <= 0 {
		options.Hour = DefaultHour
	}
	engine := NewEngine(service.deps, options.Now)
	ctx, cancel := context.WithCancel(parent)
	detach := service.runner.attach(ctx, engine)
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.loop(ctx, engine, options)
	}()
	return func() {
		cancel()
		<-done
		detach()
	}
}

func (service *Service) loop(ctx context.Context, engine *Engine, options Options) {
	if !wait(ctx, options.Initial) {
		return
	}
	for {
		if service.enabled(ctx) {
			service.round(ctx, engine)
		}
		hours := int64(todosync.DefaultIntervalHours)
		if settings, err := service.deps.Settings.Settings(ctx); err == nil {
			hours = min(max(settings.IntervalHours, todosync.MinIntervalHours), todosync.MaxIntervalHours)
		}
		if !wait(ctx, time.Duration(hours)*options.Hour) {
			return
		}
	}
}

// enabled reads the feature switch of a round.
func (service *Service) enabled(ctx context.Context) bool {
	if service.deps.Switch == nil {
		return false
	}
	enabled, err := service.deps.Switch.Enabled(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the todo sync switch, skipping the round", "error", err)
		return false
	}
	return enabled
}

// round fetches the parameter options and pushes the todos, unless a run started by hand is in progress.
func (service *Service) round(ctx context.Context, engine *Engine) {
	if service.deps.Options != nil {
		service.deps.Options.RefreshAll(ctx)
	}
	if service.runner.begin() {
		if err := engine.RunOnce(ctx); err != nil {
			slog.ErrorContext(ctx, "todo sync run did not finish", "error", err)
		}
		service.runner.end()
	}
}

// wait sleeps for delay; false means ctx ended first.
func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}
