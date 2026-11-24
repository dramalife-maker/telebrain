// Package heartbeat wakes the brain on the main conversation at a fixed interval to work through the checklist file
// HEARTBEAT.md; a reply of HEARTBEAT_OK is not sent.
package heartbeat

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
	_ "time/tzdata" // IANA zone data for hosts without a system zone database

	domain "telebrain/domain/heartbeat"
	settingsdomain "telebrain/domain/settings"
)

// Runner runs one heartbeat turn on the main conversation.
type Runner interface {
	RunHeartbeat(ctx context.Context, text string) domain.Outcome
}

// Heartbeat decides at every tick whether the brain is woken.
type Heartbeat struct {
	Settings settingsdomain.Repository
	Runner   Runner
	// Workdir is the directory that holds HEARTBEAT.md.
	Workdir string
	// Now is the clock; time.Now in production.
	Now func() time.Time
}

// zoneOf is the IANA zone called name.
func zoneOf(name string) (*time.Location, bool) {
	if name == "" || name == "Local" {
		return nil, false
	}
	location, err := time.LoadLocation(name)
	return location, err == nil
}

// TickNow reads the settings again and does one tick; the timer and the test trigger route both call it.
func (heartbeat *Heartbeat) TickNow(ctx context.Context) domain.Result {
	loaded, err := heartbeat.Settings.Load(ctx)
	if err != nil || loaded.State != settingsdomain.LoadStateLoaded {
		return domain.Result{Status: domain.ConfigUnavailable}
	}
	location, ok := zoneOf(loaded.Config.Scheduler.Timezone)
	if !ok {
		return domain.Result{Status: domain.TimezoneInvalid}
	}
	tick, turn := heartbeat.Tick(ctx, loaded.Config.Heartbeat, location, heartbeat.Now())
	return domain.Result{Status: domain.Ticked, Tick: tick, Turn: turn}
}

// Tick decides from the configuration, the active hours and the checklist file whether to run a turn, and runs it.
func (heartbeat *Heartbeat) Tick(ctx context.Context, config settingsdomain.HeartbeatConfig, location *time.Location, now time.Time) (domain.TickOutcome, domain.Outcome) {
	if !config.Enabled {
		return domain.Disabled, 0
	}
	if hours, hasHours := config.ActiveWindow(); hasHours && !hours.Contains(now.In(location)) {
		return domain.OutsideActiveHours, 0
	}
	checklist := heartbeat.readChecklist(ctx)
	if domain.IsEmptyChecklist(checklist) {
		return domain.EmptyChecklist, 0
	}
	return domain.Ran, heartbeat.Runner.RunHeartbeat(ctx, domain.BuildPrompt(checklist))
}

// readChecklist is the content of HEARTBEAT.md; a missing file or one that cannot be read is empty.
func (heartbeat *Heartbeat) readChecklist(ctx context.Context) string {
	path := filepath.Join(heartbeat.Workdir, domain.File)
	content, err := os.ReadFile(path)
	switch {
	case err == nil:
		return string(content)
	case errors.Is(err, os.ErrNotExist):
	default:
		slog.WarnContext(ctx, "could not read HEARTBEAT.md", "path", path, "error", err)
	}
	return ""
}

// period is the interval of the settings, at least a minute.
func (heartbeat *Heartbeat) period(ctx context.Context) time.Duration {
	minutes := settingsdomain.NewFirstRunConfig().Heartbeat.IntervalMinutes
	if loaded, err := heartbeat.Settings.Load(ctx); err == nil && loaded.State == settingsdomain.LoadStateLoaded {
		minutes = loaded.Config.Heartbeat.IntervalMinutes
	}
	return time.Duration(max(minutes, 1)) * time.Minute
}

// Run ticks until ctx ends: the first tick one interval after the start, then every interval; a tick that was missed is
// not made up. The interval is read again after every tick and the timer is rebuilt when it changed.
func (heartbeat *Heartbeat) Run(ctx context.Context) {
	period := heartbeat.period(ctx)
	ticker := time.NewTicker(period)
	defer func() { ticker.Stop() }()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		switch result := heartbeat.TickNow(ctx); result.Status {
		case domain.ConfigUnavailable:
			slog.WarnContext(ctx, "heartbeat could not read the settings, skipping the tick")
		case domain.TimezoneInvalid:
			slog.WarnContext(ctx, "heartbeat could not read scheduler.timezone, skipping the tick")
		default:
			slog.DebugContext(ctx, "heartbeat tick", "tick", result.Tick, "turn", result.Turn)
		}
		if wanted := heartbeat.period(ctx); wanted != period {
			period = wanted
			ticker.Reset(period)
		}
	}
}

// Handle is what the test trigger holds on the heartbeat that is running; there is none before the brain starts.
type Handle struct {
	mutex  sync.Mutex
	active *Heartbeat
}

// NewHandle creates a handle with no heartbeat.
func NewHandle() *Handle { return &Handle{} }

// Attach makes heartbeat the one TickNow uses; the returned function detaches it again.
func (handle *Handle) Attach(heartbeat *Heartbeat) (detach func()) {
	handle.mutex.Lock()
	handle.active = heartbeat
	handle.mutex.Unlock()
	return func() {
		handle.mutex.Lock()
		defer handle.mutex.Unlock()
		if handle.active == heartbeat {
			handle.active = nil
		}
	}
}

// TickNow does one tick on the attached heartbeat; running is false when there is none.
func (handle *Handle) TickNow(ctx context.Context) (result domain.Result, running bool) {
	handle.mutex.Lock()
	active := handle.active
	handle.mutex.Unlock()
	if active == nil {
		return domain.Result{}, false
	}
	return active.TickNow(ctx), true
}
