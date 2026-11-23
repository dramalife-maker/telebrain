package conversation

import (
	"context"
	"sync"
	"time"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/brain"
	"telebrain/services/heartbeat"
)

// HeartbeatSetup is what the heartbeat of a running brain needs; the zero value runs none.
type HeartbeatSetup struct {
	Settings settingsdomain.Repository
	// Handle is what the test trigger route reaches the running heartbeat through; it may be nil.
	Handle *heartbeat.Handle
}

// startHeartbeat runs the heartbeat on the brain until the returned function is called, which also waits for it.
func (service *Service) startHeartbeat(ctx context.Context, runner *brain.Brain) (stop func()) {
	setup := service.heartbeat
	if setup.Settings == nil {
		return func() {}
	}
	beat := &heartbeat.Heartbeat{Settings: setup.Settings, Runner: runner, Workdir: string(service.workdir), Now: time.Now}
	detach := func() {}
	if setup.Handle != nil {
		detach = setup.Handle.Attach(beat)
	}
	runCtx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	running.Add(1)
	go func() {
		defer running.Done()
		beat.Run(runCtx)
	}()
	return func() {
		detach()
		cancel()
		running.Wait()
	}
}
