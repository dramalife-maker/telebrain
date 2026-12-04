package selfupdate

import (
	"context"
	"time"
)

const (
	// FirstCheckDelay and CheckInterval are when the tray build looks for new versions.
	FirstCheckDelay = 30 * time.Second
	CheckInterval   = 6 * time.Hour
	// checkTimeout bounds one check.
	checkTimeout = time.Minute
)

// Run checks after first and then every interval until ctx ends, skipping a turn while automatic checking is off. It
// returns at once when the manager is disabled.
func (manager *Manager) Run(ctx context.Context, first, interval time.Duration) {
	if engine, _ := manager.snapshot(); engine == nil {
		return
	}
	timer := time.NewTimer(first)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if _, autoCheck := manager.choices(ctx); autoCheck {
			checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
			_ = manager.Check(checkCtx) // the failure is in the status and the log
			cancel()
		}
		timer.Reset(interval)
	}
}
