// Package heartbeat wakes the brain at a fixed interval to work through the checklist file HEARTBEAT.md and report to
// the main conversation; a reply of HEARTBEAT_OK is not sent.
package heartbeat

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	domain "telebrain/domain/heartbeat"
	"telebrain/domain/reminder"
	settingsdomain "telebrain/domain/settings"
	reminders "telebrain/services/reminder"

	"pkg/taipei"
)

// Runner runs one heartbeat turn in a session of its own.
type Runner interface {
	RunHeartbeat(ctx context.Context, turn domain.Turn) domain.Outcome
}

// Heartbeat decides at every tick whether the brain is woken.
type Heartbeat struct {
	Settings settingsdomain.Repository
	Runner   Runner
	// Workdir is the directory that holds HEARTBEAT.md.
	Workdir string
	// Now is the clock; time.Now in production.
	Now func() time.Time
	// Source and Notices run the preset checks and remember what they reported; without either only the checklist runs.
	Source  domain.Source
	Notices domain.NoticeStore
	// Reminders knows what the other reminders sent lately; nil skips nothing.
	Reminders *reminders.Delivery

	pruneMutex sync.Mutex
	prunedOn   string
}

// TickNow reads the settings again and does one tick; the timer and the test trigger route both call it.
func (heartbeat *Heartbeat) TickNow(ctx context.Context) domain.Result {
	loaded, err := heartbeat.Settings.Load(ctx)
	if err != nil || loaded.State != settingsdomain.LoadStateLoaded {
		return domain.Result{Status: domain.ConfigUnavailable}
	}
	tick, turn := heartbeat.Tick(ctx, loaded.Config.Heartbeat, heartbeat.Now())
	return domain.Result{Status: domain.Ticked, Tick: tick, Turn: turn}
}

// Tick decides from the configuration, the active hours (Taiwan time), the preset checks and the checklist file whether
// to run a turn, and runs it. A turn that delivered a message records the findings it listed.
func (heartbeat *Heartbeat) Tick(ctx context.Context, config settingsdomain.HeartbeatConfig, now time.Time) (domain.TickOutcome, domain.Outcome) {
	if !config.Enabled {
		return domain.Disabled, 0
	}
	if hours, hasHours := config.ActiveWindow(); hasHours && !hours.Contains(taipei.In(now)) {
		return domain.OutsideActiveHours, 0
	}
	heartbeat.pruneOncePerDay(ctx, now)
	if heartbeat.capReached(ctx, now) {
		return domain.DailyCapReached, 0
	}
	checklist := heartbeat.readChecklist(ctx)
	findings := heartbeat.findings(ctx, config, now)
	if len(findings) == 0 && domain.IsEmptyChecklist(checklist) {
		return domain.EmptyChecklist, 0
	}
	prompt, listed := domain.BuildPresetPrompt(checklist, findings)
	turn := domain.NewTurn(prompt, listed)
	outcome := heartbeat.Runner.RunHeartbeat(ctx, turn)
	heartbeat.record(ctx, outcome, turn, listed, now)
	return domain.Ran, outcome
}

// record remembers what a turn reported. A delivered turn, also one whose text was sent and some files were not, records
// its listed findings and one delivery. A briefing turn that ran and was not delivered records the briefing alone,
// without a delivery: the briefing is tried once a day, and the other findings are reported by the next tick.
func (heartbeat *Heartbeat) record(ctx context.Context, outcome domain.Outcome, turn domain.Turn, listed []domain.Finding, now time.Time) {
	if heartbeat.Notices == nil {
		return
	}
	if outcome == domain.Delivered || outcome == domain.PartlyDelivered {
		if err := heartbeat.Notices.RecordDelivery(ctx, listed, now); err != nil {
			slog.WarnContext(ctx, "could not record the heartbeat delivery", "error", err)
		}
		heartbeat.Reminders.Record(ctx, reminder.Heartbeat, reminderSubjects(listed), now)
		return
	}
	if outcome == domain.Busy || !turn.Briefing {
		return
	}
	if err := heartbeat.Notices.RecordNotices(ctx, listed[:1], now); err != nil {
		slog.WarnContext(ctx, "could not record the briefing that was not delivered", "error", err)
	}
}

// findings are what the enabled preset checks and the daily briefing find that was not reported yet, the briefing
// first; a source that cannot be read finds none.
func (heartbeat *Heartbeat) findings(ctx context.Context, config settingsdomain.HeartbeatConfig, now time.Time) []domain.Finding {
	if heartbeat.Source == nil || heartbeat.Notices == nil || (!config.CheckDue && !config.CheckInbox && !config.CheckStuck && !config.CheckBriefing) {
		return nil
	}
	snapshot, err := heartbeat.Source.Snapshot(ctx, now)
	if err != nil {
		slog.WarnContext(ctx, "could not read the data of the heartbeat checks", "error", err)
		return nil
	}
	found := domain.Evaluate(now, config, snapshot)
	if len(found) == 0 && !config.CheckBriefing {
		return nil
	}
	notices, err := heartbeat.Notices.Notices(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the heartbeat notices", "error", err)
		return nil
	}
	if config.CheckBriefing {
		if briefing, due := domain.EvaluateBriefing(now, snapshot, notices); due {
			found = append([]domain.Finding{briefing}, found...)
		}
	}
	return heartbeat.skipRemindedElsewhere(ctx, domain.Filter(now, found, notices), now)
}

// skipRemindedElsewhere leaves out the findings whose subject another reminder sent within reminder.RepeatWithin; the
// briefing stays.
func (heartbeat *Heartbeat) skipRemindedElsewhere(ctx context.Context, found []domain.Finding, now time.Time) []domain.Finding {
	recent := heartbeat.Reminders.RecentFromOthers(ctx, reminder.Heartbeat, now)
	if len(recent) == 0 {
		return found
	}
	kept := make([]domain.Finding, 0, len(found))
	for _, finding := range found {
		if finding.Kind != domain.Briefing && recent[finding.Subject] {
			continue
		}
		kept = append(kept, finding)
	}
	return kept
}

// reminderSubjects are the subjects of the listed findings other than the briefing.
func reminderSubjects(listed []domain.Finding) []string {
	subjects := make([]string, 0, len(listed))
	for _, finding := range listed {
		if finding.Kind != domain.Briefing {
			subjects = append(subjects, finding.Subject)
		}
	}
	return subjects
}

// capReached reports whether DailyCap messages were delivered on the Taiwan day of now.
func (heartbeat *Heartbeat) capReached(ctx context.Context, now time.Time) bool {
	if heartbeat.Notices == nil {
		return false
	}
	delivered, err := heartbeat.Notices.CountDelivered(ctx, now)
	if err != nil {
		slog.WarnContext(ctx, "could not count the heartbeat messages of today", "error", err)
		return false
	}
	return delivered >= domain.DailyCap
}

// pruneOncePerDay deletes the notices and deliveries older than NoticeRetentionDays at the first tick of each Taiwan day.
func (heartbeat *Heartbeat) pruneOncePerDay(ctx context.Context, now time.Time) {
	if heartbeat.Notices == nil {
		return
	}
	today := taipei.In(now).Format("2006-01-02")
	heartbeat.pruneMutex.Lock()
	defer heartbeat.pruneMutex.Unlock()
	if heartbeat.prunedOn == today {
		return
	}
	if err := heartbeat.Notices.Prune(ctx, now.AddDate(0, 0, -domain.NoticeRetentionDays)); err != nil {
		slog.WarnContext(ctx, "could not prune the heartbeat notices", "error", err)
		return
	}
	heartbeat.prunedOn = today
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

// skipMissed drops the tick that came while the last one was running, and reports whether there was one.
func skipMissed(ticks <-chan time.Time) bool {
	select {
	case <-ticks:
		return true
	default:
		return false
	}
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
		default:
			slog.DebugContext(ctx, "heartbeat tick", "tick", result.Tick, "turn", result.Turn)
		}
		if skipMissed(ticker.C) {
			slog.InfoContext(ctx, "heartbeat skipped a tick that came while the previous run was not finished")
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
